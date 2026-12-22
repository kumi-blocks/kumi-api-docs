# Kumi API Docs

A documentação da Kumi, publicada com o [Mintlify](https://mintlify.com): a arquitetura de cada módulo, os fluxos principais com diagramas e a referência das APIs, gerada do contrato que cada serviço serve.

A versão publicada do site sai da `main`. A `develop`, onde entram os contratos e as páginas novas, aparece só como preview.

## O que tem aqui e quem escreve

| Caminho | O que é | Quem escreve |
|---|---|---|
| `index.mdx`, `visao-geral/`, `implantacao/` | o que é a Kumi, os módulos, como eles se conectam e a implantação | à mão |
| `integracao/<produto>/` | o guia de quem integra o próprio sistema com um produto, passo a passo | à mão |
| `arquitetura/<área>/` | a arquitetura de cada serviço e das bibliotecas: visão geral, fluxos e conceitos, com diagramas Mermaid | à mão |
| `docs.base.json` | o tema e toda a navegação escrita à mão | à mão |
| `services/<serviço>/openapi.yaml`, `service.yaml`, `changelog.mdx` | o contrato publicado, de onde ele veio e o changelog | o workflow `openapi-publish` do serviço |
| `scripts/kumi-access.json` | em linguagem comum, o que cada escopo `customers` faz no tenant de um cliente. Sem a frase, a página usa a descrição do contrato | à mão |
| `docs.json`, `erros.mdx`, `acessos.mdx`, `services/<serviço>/errors.mdx` | a navegação completa, o catálogo de erros, quem pode chamar cada escopo ([ADR 42](https://github.com/kumi-blocks/architecture/blob/develop/adr/42-padrao-unico-de-acesso.md)) e os erros por rota | `scripts/build-nav.sh` |

Nunca edite à mão o que o workflow ou o `build-nav.sh` geram: o CI reprova um `docs.json`, uma página de erros ou a de acessos diferente do que o script gera.

## Como o contrato de um serviço chega aqui

Cada serviço com API pública chama o workflow `openapi-publish` do [`kumi-blocks/tools`](https://github.com/kumi-blocks/tools). Em todo PR do serviço para a `develop`, ele exporta o OpenAPI que o binário serve e confere drift, lint e quebra de compatibilidade contra o contrato publicado aqui. Quando um merge na `develop` do serviço muda o contrato, o workflow abre, ou atualiza, o PR `openapi/<serviço>` deste repositório, com o contrato, uma entrada no changelog e a navegação regenerada. Se alguém ganha acesso a uma rota, o PR leva a etiqueta `access-widened`, e o status `access-review` espera a aprovação do dono do acesso no último commit: quem a variável `ACCESS_OWNERS` do repositório lista ou, sem ela, quem pode escrever aqui. O PR entra quando o CI daqui fica verde ([ADR 38](https://github.com/kumi-blocks/architecture/blob/develop/adr/38-documentacao-publicada-a-partir-da-develop.md)).

Cada serviço ganha uma aba com a referência (uma página por operação, gerada pelo Mintlify a partir do `openapi.yaml`), o changelog e os erros por rota. O Mado, o console, não publica contrato: a API dele é o backend privado do console.

## O que o CI confere

`scripts/check.sh`:

- o `docs.json`, a página de acessos e as de erro são o que o `build-nav.sh` gera;
- todo serviço tem `openapi.yaml`, `service.yaml` e `changelog.mdx`;
- o `openapi.yaml` passa no vacuum com as regras do `kumi-apitools`;
- cada rota começa com o prefixo do serviço na borda uma vez só. Um serviço com prefixo `/` é dono da raiz do próprio host (o Kagi, em `auth.kumi.dev`): o servidor não tem caminho, e nenhum outro serviço divide o host com ele;
- nenhum `operationId` se repete entre serviços;
- todo código de erro que uma rota declara está no catálogo do serviço, e um código tem o mesmo status e título em todos os serviços.

Depois, `scripts/test.sh` testa os dois scripts, e o `mint validate` e o `mint broken-links` conferem o site.

## Uso local

Precisa de `yq`, `jq`, `shellcheck` e do Node da versão em `.node-version`. O `make` usa o `kumi-apitools` de um checkout do `tools` ao lado deste repositório.

```sh
make nav            # regenera docs.json e as páginas de acessos e de erro
make check test     # o que o CI confere
make mint-validate  # mint validate e mint broken-links
make dev            # o site em http://localhost:3000
```

## Escrever uma página

1. Crie o `.mdx` com `title` e `description` no frontmatter.
2. Coloque a página em `docs.base.json`, no grupo dela.
3. Rode `make nav check mint-validate`.

Diagramas vão em blocos ` ```mermaid `. Cada fato da página precisa estar no código da `develop` do serviço; quando um ADR e o código discordam, a página descreve o código.
