# Estado do projeto

Última atualização: 31/12/2026.

<!-- TOC -->
- [Verificado](#verificado)
- [Parcialmente verificado](#parcialmente-verificado)
- [Não implementado ou não disponível](#não-implementado-ou-não-disponível)
<!-- /TOC -->

## Verificado

- Compilação dos pacotes Go.
- Inicialização e migrations SQLite.
- Configuração inicial e autenticação com Argon2id.
- Login e redirecionamento autenticado.
- Endpoint `/health`.
- Testes de senha, banco e formatação financeira.
- Exportação de dados por endpoints CSV.
- Backup SQLite por `VACUUM INTO`.

## Parcialmente verificado

- Interface de produtos e frente de caixa por inspeção estática.
- Abertura e fechamento de caixa.
- Cancelamento e movimentação de estoque.

## Não implementado ou não disponível

- Integrações fiscais e TEF.
- Leitores físicos e impressoras físicas.
- Testes Playwright completos.
- Testes de acessibilidade automatizados.
