# Backup e restauração

<!-- TOC -->
- [Backup](#backup)
- [Restauração](#restauração)
<!-- /TOC -->

## Backup

Com o servidor em execução, use `make backup` para copiar o arquivo SQLite ou `GET /api/v1/exports/backup.db` como administrador para gerar um backup consistente por `VACUUM INTO`.

## Restauração

1. Pare o servidor.
2. Preserve o banco atual.
3. Substitua `data/meridian.db` pelo arquivo validado.
4. Inicie o servidor e execute o endpoint `/health`.
