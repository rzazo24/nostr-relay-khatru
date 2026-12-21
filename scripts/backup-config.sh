#!/usr/bin/env bash
# Copia de seguridad de la configuración que no está en git: .env, sites/*.caddy, crontab, reglas del cortafuegos y las
# rutas extra de INCLUDE_FILE. Deja un config-<fecha>.tar.gz junto a las copias de la base.
#
# NO es para claves: si algún archivo contiene algo con pinta de clave o de secreto, no se guarda nada y sale con error
# (dice en qué archivo, nunca enseña el contenido).
#
# Uso:
#   ./scripts/backup-config.sh
#
# Variables de entorno opcionales:
#   BACKUP_DIR      dónde guardar los .tar.gz (default: ~/backups/nostr-relay-khatru)
#   RETENTION_DAYS  cuántos días de copias conservar (default: 14)
#   INCLUDE_FILE    rutas extra, relativas a $HOME, una por línea; admite comodines y # comentarios
#                   (default: ~/.config/backup-config/include.txt)

set -euo pipefail
umask 077

REPO_DIR="$(cd "$(dirname "$0")/.." && pwd)"
BACKUP_DIR="${BACKUP_DIR:-$HOME/backups/nostr-relay-khatru}"
RETENTION_DAYS="${RETENTION_DAYS:-14}"
INCLUDE_FILE="${INCLUDE_FILE:-$HOME/.config/backup-config/include.txt}"

STAGE="$(mktemp -d)"
trap 'rm -rf "$STAGE"' EXIT
mkdir -p "$BACKUP_DIR" "$STAGE/relay/sites" "$STAGE/home" "$STAGE/system"

[ -f "$REPO_DIR/.env" ] && cp "$REPO_DIR/.env" "$STAGE/relay/env"
find "$REPO_DIR/sites" -maxdepth 1 -name '*.caddy' -exec cp -t "$STAGE/relay/sites" {} +
crontab -l > "$STAGE/system/crontab" 2>/dev/null || true
for f in rules.v4 rules.v6; do # solo root puede leerlas; sin sudo sin contraseña se omiten
  sudo -n cat "/etc/iptables/$f" > "$STAGE/system/iptables-$f" 2>/dev/null \
    || { rm -f "$STAGE/system/iptables-$f"; echo "aviso: no se pudo leer /etc/iptables/$f" >&2; }
done

if [ -f "$INCLUDE_FILE" ]; then
  while IFS= read -r line; do
    [[ -z "$line" || "$line" == \#* ]] && continue
    found=0
    while IFS= read -r path; do
      [ -e "$HOME/$path" ] || continue
      found=1
      (cd "$HOME" && cp -r --parents -t "$STAGE/home" -- "$path")
    done < <(cd "$HOME" && compgen -G "$line" || true)
    [ "$found" = 1 ] || echo "aviso: no existe: $line" >&2
  done < "$INCLUDE_FILE"
fi

SECRETS='nsec1[02-9ac-hj-np-z]{20}|ncryptsec1[02-9ac-hj-np-z]{20}|(bunker|nostr\+walletconnect)://[^ ]*secret=[0-9A-Za-z]{8}|BEGIN [A-Z ]*PRIVATE KEY|sk-ant-[A-Za-z0-9]|gh[pousr]_[A-Za-z0-9]{20}'
if HITS="$(cd "$STAGE" && grep -rlEI "$SECRETS" .)"; then
  echo "parece haber una clave en estos archivos; no se guarda nada:" >&2
  echo "$HITS" >&2
  exit 1
fi

OUT="$BACKUP_DIR/config-$(date -u +%Y%m%dT%H%M%SZ).tar.gz"
tar -C "$STAGE" -czf "$OUT.part" .
gzip -t "$OUT.part"
mv "$OUT.part" "$OUT"
echo "[$(date -u +%FT%TZ)] configuración guardada: $OUT ($(du -h "$OUT" | cut -f1), $(tar -tzf "$OUT" | grep -vc '/$') archivos)"

find "$BACKUP_DIR" -name 'config-*.tar.gz' -mtime "+${RETENTION_DAYS}" -print -delete
