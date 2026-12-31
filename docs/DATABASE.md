# Banco de dados

O banco padrão é SQLite em `data/meridian.db`.

<!-- TOC -->
- [Regras](#regras)
<!-- /TOC -->

## Regras

- Chaves estrangeiras habilitadas.
- WAL habilitado.
- Transações explícitas para operações financeiras.
- Dinheiro armazenado em centavos.
- Quantidade decimal armazenada em milésimos.
- Movimentações de estoque são registros históricos.
