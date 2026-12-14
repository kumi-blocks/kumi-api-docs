# kumi-api-docs

Documentação do produto Kumi montada a partir dos contratos que cada serviço publica (ADR-0009). Ninguém edita a spec do produto nem o catálogo de erros: os dois são saída do `make bundle`.

```
manifest.yaml            bloco → serviço, pasta de origem, versão lançada, specs e catálogo
prefixes.yaml            registro de prefixos de erro (KUMI → platform, KURA → kura)
openapi/kumi.v1.yaml     spec do produto (gerada)
openapi/<bloco>.v1.yaml  spec de cada bloco (gerada)
errors/catalog.yaml      todos os códigos, com dono e operações que os devolvem (gerado)
errors/catalog.md        o mesmo em markdown (gerado)
scripts/                 test-conflicts.sh
testdata/                bloco de mentira usado pelo make test
```

## Comandos

| Comando | O que faz |
|---|---|
| `make bundle` | lê cada bloco na tag `v<versão>` do manifesto e gera `openapi/` e `errors/` |
| `make bundle STRICT=1` | o mesmo, mas falha se a tag não existir (CI) |
| `make bump BLOCK=kura VERSION=X.Y.Z` | atualiza a versão do bloco no `manifest.yaml` |
| `make lint` | monta em `out/lint` sem mexer no que está commitado |
| `make test` | injeta rota, `operationId` e prefixo repetidos e confere que o bundle falha |

`SOURCES_ROOT` é a pasta onde ficam as origens citadas no manifesto. Na pasta de trabalho é `..` (`libs/kumi-core`, `services/core-kura`); num clone isolado é `.sources`, onde o `make` clona cada bloco na tag `v<versão>` do manifesto.

Sem a tag da versão, o bundle avisa e lê a árvore de trabalho.

## O que reprova o bundle

- rota declarada por dois blocos, inclusive com nomes de parâmetro diferentes (`/x/{id}` e `/x/{x_id}`);
- `operationId` repetido;
- componente (`schemas`, `parameters`, ...) ou tag com o mesmo nome e conteúdo diferente; iguais entram uma vez;
- versão de OpenAPI diferente entre specs;
- prefixo não registrado, registrado para outro dono ou usado por dois blocos;
- catálogo inválido (código faltando, fora de sequência, repetido);
- código citado no OpenAPI (`x-kumi-error-codes` ou texto) que não existe em nenhum catálogo.

## Fluxo de release de um bloco

1. A squad muda `api/` no repo do serviço, roda `make api-lint api-breaking api-generate` e faz merge.
2. `make api-release VERSION=X.Y.Z` no serviço mostra as tags (`vX.Y.Z` e `api/gen/go/vX.Y.Z`).
3. Depois das tags, o release abre um PR aqui com `make bump BLOCK=<bloco> VERSION=X.Y.Z` e `make bundle STRICT=1`. A plataforma aprova.

Prefixo novo: PR em `prefixes.yaml` antes do primeiro release do bloco.

## Como um site de docs lê isto

A plataforma de docs ainda não foi escolhida (Mintlify ou um site open-source). O repo gera só YAML e markdown, que qualquer uma lê:

- **Referência da API:** aponte o site para `openapi/kumi.v1.yaml`. Cada operação tem `x-kumi-block` (bloco dono), `x-kumi-surface` e `x-kumi-error-codes`; `x-tagGroups` agrupa as tags por bloco, no formato que Redoc e Scalar já entendem. Para uma página por bloco, use `openapi/<bloco>.v1.yaml`.
- **Catálogo de erros:** inclua `errors/catalog.md` como página, ou gere a página a partir de `errors/catalog.yaml` (código, nome, status, gRPC, título, dono e operações).
- **Versões:** `info.x-kumi-blocks` diz a versão de cada bloco publicada nesta montagem.

O site é só um consumidor: o conteúdo continua vindo do `make bundle`.

## Build fora do workspace

O repositório compila e testa sozinho, sem o `go.work` e sem a raiz do workspace.

```bash
gh auth setup-git
```

```bash
export GOPRIVATE='github.com/kumi-labs/*'
```

```bash
make lint test
```
