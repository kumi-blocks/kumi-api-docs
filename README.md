# kumi-api-docs

Documentação do produto Kumi montada a partir dos contratos que cada serviço publica (ADR-0009). Ninguém edita a spec do produto nem o catálogo de erros: os dois são saída do `make bundle`.

```
manifest.yaml            bloco → serviço, pasta de origem, versão lançada, specs e catálogo
prefixes.yaml            registro de prefixos de erro (KUMI → platform, KURA → kura)
openapi/kumi.v1.yaml     spec do produto (gerada)
openapi/<bloco>.v1.yaml  spec de cada bloco (gerada)
errors/catalog.yaml      todos os códigos, com dono e operações que os devolvem (gerado)
errors/catalog.md        o mesmo em markdown (gerado)
public.yaml              o que a doc pública mostra: as APIs (spec, prefixo da borda), hosts, prefixos de erro (ADR-0019)
site/                    projeto Mintlify da doc pública (docs.json, guias MDX, spec e referência geradas)
cmd/docsgen              gera a spec pública, a referência e o catálogo em site/ e roda as checagens
package.json             CLI do Mintlify com versão fixa, só para preview e checagem local
scripts/                 test-conflicts.sh, test-docsite.sh, edge-routes.sh
testdata/                bloco de mentira usado pelo make test
```

## Comandos

| Comando | O que faz |
|---|---|
| `make bundle` | lê cada bloco na tag `v<versão>` do manifesto e gera `openapi/` e `errors/` |
| `make bundle STRICT=1` | o mesmo, mas falha se a tag não existir (CI) |
| `make bump BLOCK=kura VERSION=X.Y.Z` | atualiza a versão do bloco no `manifest.yaml` |
| `make lint` | monta em `out/lint` sem mexer no que está commitado |
| `make test` | injeta rota, `operationId` e prefixo repetidos e confere que o bundle falha; testes Go; casos negativos da doc; `make check STRICT=1` |
| `make docs-generate` | gera em `site/` a spec pública, uma página de referência por operação e o catálogo de erros |
| `make docs-check` | confere a doc pública (lista abaixo) |
| `make docs-dev` | preview local com `mint dev` em `http://localhost:3000`, sem conta |
| `make docs-mint` | `mint validate` e `mint broken-links` |
| `make check` | `make bundle` + `git diff` em `openapi/` e `errors/` (o commitado tem de ser igual à versão lançada) e `make docs-check` |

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

## Doc pública no Mintlify (ADR-0019)

A doc pública do Kura é o projeto Mintlify em `site/`. Só essa pasta é publicada.

| Em `site/` | De onde vem |
|---|---|
| `docs.json` | escrito à mão: tema, abas e navegação |
| `*.mdx` | guias em português, escritos à mão |
| `openapi/kura.yaml` | **gerado** do `openapi/kura.v1.yaml`: caminhos com `/ledger`, servidor público, sem extensões internas |
| `referencia/<tag>/<operação>.mdx` | **gerado**: uma página por operação (`openapi: "POST /ledger/v1/transactions"`), em inglês |
| `erros/catalogo.mdx` | **gerado** do `errors/catalog.yaml`, só `KUMI`, `KURA` e `TORII` |

Depois de um `make bump` do Kura, rode `make bundle STRICT=1 docs-generate`, ponha cada página nova da referência no `docs.json` e cite a operação nova num guia.

Nos guias:

- Cite uma operação linkando a página dela: `[lançar](/referencia/transactions/create-transaction)`.
- Marque um exemplo JSON para ser validado no schema com um comentário MDX logo antes do bloco. O comentário não aparece na página:

  ````mdx
  {/* op: createTransaction request */}
  ```json
  {"ledger_id": "..."}
  ```
  ````

  Use `request` ou `response <status>`.
- Escreva `R\$`: um `$` solto abre fórmula no Mintlify.

O `make docs-check` (no CI, dentro do `make test`) falha, listando tudo de uma vez, quando:

- o que está em `site/` difere do que o bundle gera (`make docs-generate` e commit);
- uma operação não tem página no `docs.json`, ou uma página existe e não está na navegação;
- uma operação do contrato não é citada por nenhum guia, ou um guia linka uma página que não existe;
- um exemplo do contrato ou um bloco marcado num guia não valida no schema;
- uma operação não está na tabela de rotas do `edge-torii` na versão do manifesto (método, caminho e escopo), ou o prefixo da borda difere do `public.yaml`;
- um arquivo de `site/` tem um host fora de `allowed_hosts`, um IP, um termo de `forbidden_terms`, um padrão de `forbidden_patterns`, um `/v1/` sem o prefixo da borda ou um `$` solto.

Cada API pública é uma entrada em `apis` no `public.yaml`: spec do bundle, spec pública, pasta da referência, módulo e prefixo na borda, servidor e descrição. Hoje só o Kura. Um produto novo (os webhooks do Nagare, no KUM-45) entra com mais uma entrada, as páginas dele no `docs.json` e, se precisar, um host em `allowed_hosts`. As checagens valem para todas as APIs: operationId repetido entre duas APIs reprova.

O `scripts/test-docsite.sh` quebra cada uma dessas regras numa cópia e confere que o `docsgen check` reprova. O job `mintlify` do CI roda `mint validate` e `mint broken-links` no Node do `.node-version` (o npm fica em `packageManager` no `package.json`), com `npm ci` sobre o `package-lock.json`.

### Publicar (passos do dono da conta)

Nada aqui pede conta, e nenhum token do Mintlify fica no repo. Quem tem a conta faz:

1. Criar a conta no Mintlify e escolher o plano.
2. Instalar o GitHub App do Mintlify só no repo `kumi-labs/kumi-api-docs` ("Only select repositories"). Precisa de admin da org.
3. No dashboard (Git settings), apontar o repo, a branch publicada e a pasta `site` como diretório da doc.
4. Configurar o domínio próprio quando o KUM-77 decidir o nome: o dashboard mostra os registros DNS. Até lá a doc fica no subdomínio do Mintlify.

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
