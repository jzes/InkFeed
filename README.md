# InkFeed

Sua edição matinal de notícias, direto no Kindle.

O InkFeed reúne notícias de diversas fontes, incluindo feeds RSS, organiza uma edição matinal e envia para o Kindle.

> 🚧 Projeto em desenvolvimento. As funcionalidades descritas ainda estão sendo construídas.

## Proposta

- Reunir notícias de múltiplas fontes.
- Preparar uma edição matinal em formato adequado para leitura no Kindle.
- Enviar a edição ao dispositivo automaticamente.

Desenvolvido em Go.

## Gerar uma edição

Requer Go e Google Chrome ou Chromium instalado.

```bash
go run ./cmd/inkfeed -output inkfeed.pdf https://go.dev/blog/feed.atom
```

A edição usa até três notícias por padrão. Configure `MAX_ARTICLES` com um inteiro positivo para alterar o limite total, respeitando a ordem dos feeds e das notícias:

```bash
MAX_ARTICLES=2 go run ./cmd/inkfeed -output inkfeed.pdf https://go.dev/blog/feed.atom
```

O limite é aplicado na criação das notícias pelo reader; o feed ainda é baixado e interpretado por inteiro. O designer recebe apenas as notícias selecionadas, sem aplicar outro limite.

A capa mostra os resumos e o número da página de cada matéria. Textos longos continuam nas páginas seguintes; resumos na capa ficam limitados a três linhas. Quando o feed não traz o conteúdo completo, a matéria usa o resumo. O layout atual tem uma única página de capa: limites maiores podem exceder seu espaço e impedir a geração do PDF.

Se o navegador não for encontrado automaticamente, informe seu executável com `-chrome /caminho/do/navegador` antes das URLs.

A CLI inicia e valida o navegador antes de buscar os feeds. Se o Chrome/Chromium não estiver disponível ou não puder iniciar, a execução é interrompida sem fazer requisições RSS. O navegador é encerrado ao final da execução, inclusive em caso de erro.

Se uma fonte falhar, a CLI tenta as seguintes e pode gerar uma edição parcial. Nesse caso, retorna um erro ao final, mesmo que o PDF tenha sido gerado ou enviado. Falhas posteriores de geração ou envio preservam também as causas dos feeds; um código de saída de erro não significa necessariamente que nenhum envio ocorreu.

## Enviar ao Kindle

Configure as variáveis de ambiente do seu provedor SMTP:

```bash
export SMTP_HOST="smtp.example.com"
export SMTP_PORT="587"
export SMTP_USERNAME="seu-usuario"
export SMTP_PASSWORD="sua-senha-de-aplicativo"
export SMTP_FROM="voce@example.com"
export KINDLE_EMAIL="seu-dispositivo@kindle.com"

go run ./cmd/inkfeed -send -output inkfeed.pdf https://g1.globo.com/rss/g1/tecnologia/
```

O `paperboy` envia o PDF como anexo, com STARTTLS obrigatório (porta padrão 587) ou TLS direto na porta 465. Sem `-send`, a edição é apenas gerada localmente.

Autorize o endereço de `SMTP_FROM` na lista de remetentes aprovados do Send to Kindle na Amazon. A Amazon pode solicitar confirmação do envio; a aceitação pelo servidor SMTP não garante a entrega ao dispositivo. Não coloque credenciais no repositório.

## Testes

```bash
go test -race -count=1 ./...
go vet ./...
```

Os testes de PDF e do fluxo completo da CLI precisam de Chrome/Chromium e são pulados se ele não estiver instalado. Os testes de envio usam servidores SMTP locais e certificados de teste, sem enviar e-mails reais nem desativar a verificação TLS.
