#!/bin/sh
# Install a single unpacked revision. Leave existing builds and data untouched.
set -eu
umask 077
cd "$(dirname "$0")"
revision=$(cat REVISION)
printf '%s\n' "$revision" | grep -Eq '^[0-9a-f]{40}$' || { echo "Invalid build revision" >&2; exit 1; }
[ "${#revision}" -eq 40 ] || exit 1
label="0.2.0-dev-$(printf '%.10s' "$revision")"
base="$HOME/.local/share/SteadyNet"
destination="$base/$label"
apps="${XDG_DATA_HOME:-"$HOME/.local/share"}/applications"
shortcut="$apps/steadynet-$label.desktop"
# Desktop Entry Exec has its own quoting rules. Reject ambiguous paths.
case "$HOME" in
  /*) ;;
  *) echo "HOME must be absolute" >&2; exit 1 ;;
esac
case "$HOME" in
  *[!A-Za-z0-9_./\ -]*) echo "Unsupported HOME path for desktop launcher" >&2; exit 1 ;;
esac
for file in SteadyNet steadyctl steadynetd icon.png REVISION LICENSE THIRD_PARTY.txt steadynet.service docs/QUICKSTART.md docs/MANAGEMENT.md docs/INTEGRATIONS.md docs/openapi.yaml docs/foundation/PROFILES.md; do
  [ -f "$file" ] || { echo "Unpack the complete archive. Missing $file" >&2; exit 1; }
done
mkdir -p "$base" "$apps"
if [ -e "$shortcut" ] || [ -L "$shortcut" ]; then
  echo "This shortcut already exists" >&2
  exit 1
fi
mkdir "$destination"
mkdir -p "$destination/docs/foundation"
for name in SteadyNet steadyctl steadynetd; do
  install -m 700 "$name" "$destination/$name"
done
for name in REVISION LICENSE THIRD_PARTY.txt icon.png docs/QUICKSTART.md docs/MANAGEMENT.md docs/INTEGRATIONS.md docs/openapi.yaml docs/foundation/PROFILES.md; do
  install -m 600 "$name" "$destination/$name"
done
sed "s/@BUILD@/$label/g" steadynet.service > "$destination/steadynet.service"
set -C
cat > "$shortcut" <<EOF
[Desktop Entry]
Type=Application
Name=Nervisk $label
Comment=Nervisk network monitor
Exec="$destination/SteadyNet"
Icon=$destination/icon.png
Terminal=false
Categories=Network;Monitor;
EOF
printf 'Installed %s\n' "$destination"
printf '%s\n' 'Stop any earlier service and back up your data before starting a newer version.'
