# Instalação

Este documento descreve a instalação local do MERIDIAN POS.

<!-- TOC -->
- [Pré-requisitos](#pré-requisitos)
- [Linux e macOS](#linux-e-macos)
- [Windows](#windows)
- [Configuração inicial](#configuração-inicial)
<!-- /TOC -->

## Pré-requisitos

- Go 1.25 ou superior.
- Permissão de gravação no diretório do banco.

## Linux e macOS

```bash
cp .env.example .env
mkdir -p data
go run ./cmd/pos
```

## Windows

```powershell
Copy-Item .env.example .env
New-Item -ItemType Directory -Force data
go run ./cmd/pos
```

## Configuração inicial

Abra `http://localhost:8080/configuracao-inicial`, informe nome, usuário e uma senha com pelo menos 12 caracteres.
