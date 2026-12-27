const WIDTH = 800; // sharp at the largest size a cover is shown

// Cuts the picture to the shape of a cover, around its middle, and makes it small enough to store.
export async function coverImage(file: File): Promise<Blob> {
  const picture = await createImageBitmap(file).catch(() => {
    throw new Error("Não deu para abrir esta imagem. Use jpg, png ou webp.");
  });
  const width = Math.min(picture.width, (picture.height * 2) / 3);
  const height = (width * 3) / 2;
  const canvas = document.createElement("canvas");
  canvas.width = Math.round(Math.min(WIDTH, width));
  canvas.height = Math.round((canvas.width * 3) / 2);
  const paint = canvas.getContext("2d")!;
  paint.fillStyle = "#fff"; // behind transparent pictures
  paint.fillRect(0, 0, canvas.width, canvas.height);
  paint.imageSmoothingQuality = "high";
  paint.drawImage(picture, (picture.width - width) / 2, (picture.height - height) / 2, width, height, 0, 0, canvas.width, canvas.height);
  picture.close();
  return new Promise((done, fail) =>
    canvas.toBlob((blob) => (blob ? done(blob) : fail(new Error("Não deu para preparar esta imagem."))), "image/jpeg", 0.88),
  );
}
