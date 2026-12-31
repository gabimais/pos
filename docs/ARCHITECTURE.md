# Arquitetura

O sistema é um monólito modular em Go, otimizado para uma única máquina ou servidor pequeno.

<!-- TOC -->
- [Componentes](#componentes)
- [Integridade](#integridade)
<!-- /TOC -->

## Componentes

- `cmd/pos`: inicialização HTTP e encerramento gracioso.
- `internal/app`: rotas, sessões, interface e regras operacionais.
- `internal/auth`: hashing Argon2id e verificação de senha.
- `internal/database`: conexão SQLite e migrations.
- `cmd/pos/web`: ativos HTML, CSS e JavaScript.

## Integridade

Vendas e ajustes de estoque são executados em transações SQLite. Valores monetários são inteiros em centavos e quantidades usam milésimos da unidade.
