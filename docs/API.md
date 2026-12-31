# API REST

A API utiliza JSON em `/api/v1`.

<!-- TOC -->
- [Autenticação](#autenticação)
- [Produtos](#produtos)
- [Vendas](#vendas)
- [Estoque](#estoque)
- [Caixa](#caixa)
- [Exportações](#exportações)
- [Formato de erro](#formato-de-erro)
<!-- /TOC -->

## Autenticação

- `POST /api/v1/auth/login`
- `POST /api/v1/auth/logout`
- `GET /api/v1/auth/me`

## Produtos

- `GET /api/v1/products?q=termo`
- `POST /api/v1/products`

## Vendas

- `POST /api/v1/sales`
- `POST /api/v1/sales/{id}/hold`
- `POST /api/v1/sales/{id}/resume`
- `POST /api/v1/sales/{id}/complete`
- `POST /api/v1/sales/{id}/cancel`

## Estoque

- `GET /api/v1/inventory/movements`
- `POST /api/v1/inventory/adjustments`

## Caixa

- `GET /api/v1/registers/current`
- `POST /api/v1/registers/open`
- `POST /api/v1/registers/close`

## Exportações

- `GET /api/v1/exports/products.csv`
- `GET /api/v1/exports/sales.csv`
- `GET /api/v1/exports/backup.db`

## Formato de erro

```json
{"error":{"code":"validation_error","message":"Dados inválidos."}}
```
