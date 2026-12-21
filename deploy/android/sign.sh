#!/usr/bin/env bash
set -euo pipefail
umask 077
cd /private
tools="$ANDROID_HOME/build-tools/35.0.0"
if [[ ! -e launcher.p12 && ! -e password && ! -e launcher.apk ]]; then
  openssl rand -hex 32 > password
  keytool -genkeypair -storetype PKCS12 -keystore launcher.p12 -alias launcher \
    -storepass:file password -keypass:file password -keyalg RSA -keysize 3072 \
    -validity 10000 -dname "CN=Singularity MDM Android"
fi
if [[ ! -s launcher.p12 || ! -s password ]]; then
  echo "Incomplete Android signing identity. Restore android-private from backup." >&2
  exit 1
fi
"$tools/apksigner" sign --ks launcher.p12 --ks-key-alias launcher \
  --v4-signing-enabled false --ks-pass file:password \
  --out next.apk /input/unsigned.apk
"$tools/apksigner" verify --verbose next.apk
info=$("$tools/aapt" dump badging next.apk | sed -n '1p')
[[ $info == "package: name='com.hmdm.launcher' "* ]]
code=$(cut -d "'" -f4 <<< "$info")
version=$(cut -d "'" -f6 <<< "$info")
[[ $code =~ ^[0-9]+$ && $version =~ ^[a-zA-Z0-9._-]+$ ]]
mv next.apk launcher.apk
printf '%s %s\n' "$code" "$version" > next.version
mv next.version version
