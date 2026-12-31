# MERIDIAN POS

Sistema de frente de caixa e operações comerciais para supermercados brasileiros.

<!-- TOC -->
- [Status](#status)
- [Funcionalidades](#funcionalidades)
- [Tecnologias](#tecnologias)
- [Pré-requisitos](#pré-requisitos)
- [Início rápido](#início-rápido)
- [Comandos](#comandos)
- [Banco de dados](#banco-de-dados)
- [Documentação](#documentação)
- [Limitações conhecidas](#limitações-conhecidas)
<!-- /TOC -->

## Status

Implementação funcional em desenvolvimento. O núcleo de banco, autenticação, produtos, estoque, vendas, caixa e interface está disponível.

## Funcionalidades

- Administração inicial segura do primeiro usuário.
- Login, sessão, logout e papéis de administrador, gerente e operador.
- Frente de caixa com pesquisa, carrinho, pagamentos e cálculo de troco.
- Produtos, estoque e movimentações.
- Histórico de vendas e cancelamento autorizado.
- Abertura e fechamento de caixa.
- Exportação CSV de produtos e vendas.
- Backup SQLite consistente.

## Tecnologias

- Go e biblioteca padrão `net/http`.
- SQLite com o driver puro Go `modernc.org/sqlite`.
- Argon2id com `golang.org/x/crypto`.
- HTML, CSS e JavaScript sem pipeline de frontend.

## Pré-requisitos

- Go 1.25 ou superior.
- Python 3 para automação de documentação.
- Sistema operacional Linux, macOS ou Windows.

## Início rápido

```bash
cp .env.example .env
go run ./cmd/pos
```

Acesse `http://localhost:8080`. Na primeira execução, crie o administrador em `/configuracao-inicial`.

## Comandos

```bash
make run
make build
make test
make test-race
make lint
make backup
```

## Banco de dados

O arquivo padrão é `data/meridian.db`. As migrations estão em `internal/database/migrations`.

## Documentação

- [Índice de documentação](docs/INDEX.md)
- [Instalação](docs/INSTALLATION.md)
- [API](docs/API.md)
- [Regras de banco](docs/DATABASE.md)
- [Guia do usuário](docs/USER_GUIDE.md)
- [Estado do projeto](docs/PROJECT_STATUS.md)

## Limitações conhecidas

- Integrações fiscais, TEF, impressão física e leitores físicos não estão implementadas.
- O cenário inicial usa um único usuário/terminal por sessão.
- A interface usa recursos do navegador e não possui pipeline de build.
