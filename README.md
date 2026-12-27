# Entretons

Livros com música e efeitos sonoros: um editor de histórias em páginas e um leitor em que a trilha muda conforme a cena e as palavras marcadas tocam sons.

## Rodar

Precisa de Go e Node.js. Primeiro gere as telas:

    cd web
    npm install
    npm run build

Depois abra o programa (um só, em uma porta só):

    cd api
    go run .

Abra http://localhost:3000: a biblioteca, de onde se lê e se edita cada livro. O que é excluído fica guardado por 30 dias. Textos e áudios ficam em `data/`.

No Windows, dá para ter um atalho na área de trabalho, que liga o programa e abre em janela própria (com o WebView2, que já vem no Windows 11). Ao fechar no X, ele pergunta se é para fechar ou deixar em segundo plano:

    powershell -ExecutionPolicy Bypass -File criar-atalho.ps1

Rode de novo depois de mudar algo em `api/`, com o programa fechado.

Depois de mudar algo em `web/`, gere as telas de novo:

    cd web
    npm run build

Para mexer bastante nas telas, `npm run dev` mostra as mudanças na hora, na porta 3100, com o programa acima rodando.

## Livro de exemplo

Na primeira vez que o programa abre, a estante já vem com um livro que usa tudo: músicas por cena, efeitos nas palavras, capa e formato de página. Ele vem da pasta `exemplo/`; excluído, não volta. A história é de Natã Junior; os autores e as licenças dos sons estão em `exemplo/CREDITOS.md`.

## Formato da página

Um livro importado de docx, odt ou pdf guarda o papel, as margens, a fonte, os espaços e as páginas do arquivo, e abre assim na leitura. Quem lê pode trocar para "Adaptado à tela", em que as linhas quebram conforme a tela. No editor, "Página" muda o papel, as margens e a letra do livro todo, e volta ao formato do arquivo. A fonte do arquivo só aparece igual em um computador que a tenha.

## Efeitos sonoros

No editor, selecione uma palavra ou um trecho e use "Som". Na leitura, essas palavras aparecem sublinhadas, com um ícone de som, e o efeito toca quando se clica nelas; outro clique para. Os que repetem (chuva, fogueira) param também quando o trecho sai da tela.

## Importar

"Importar livro", na biblioteca, cria um livro novo; "Importar", no editor, acrescenta ao livro aberto. Aceitam docx, doc, pdf, odt, rtf, epub, txt, md e html (até 100 MB). No editor, as páginas entram no fim do livro
ou, se ele estiver em branco, no lugar dele. Imagens, listas e notas de rodapé ficam de fora. O que vem da formatação:

- docx, odt, rtf, epub e html: negrito, itálico, sublinhado, riscado, alinhamento e títulos;
- doc: tudo isso menos alinhamento e títulos (os "Capítulo 1" são reconhecidos pelo texto);
- pdf: negrito e itálico;
- md: negrito, itálico, títulos e citações.
