#!/usr/bin/env bash
set -euo pipefail

repo=$(cd "$(dirname "$0")/.." && pwd)
revision=a9c1590d9bf8b3ab3b13bba1d2777c7eb3ea6130
user=$(id -un)
group=$(id -gn)
if (( EUID == 0 )); then
    echo "Run from a real non-root guest login." >&2
    exit 1
fi

case "$*" in
    --install)
        prefix=/usr/local/lib/omalauncher-fcron-3.4.1
        etc=/etc/fcron
        spool=/var/spool/fcron
        run=/run
        for path in "$prefix" /usr/local/bin/fcrontab /usr/local/sbin/fcron; do
            if [[ -e $path || -L $path ]]; then
                echo "Refusing to replace $path" >&2
                exit 1
            fi
        done
        [[ -r $etc/fcron.conf && -w $spool && -w $run ]]
        work=$(mktemp -d)
        ;;
    --test\ /*)
        work=$2
        mkdir "$work"
        prefix=$work/install
        etc=$work/etc
        spool=$work/spool
        run=$work/run
        mkdir -m 700 "$etc" "$spool" "$run"
        ;;
    *)
        echo "Usage: $0 --install | --test /absolute/new-directory" >&2
        exit 2
        ;;
esac

cd "$work"
git init -q source
cd source
git fetch --depth=1 https://github.com/yo8192/fcron.git refs/tags/ver3_4_1
[[ $(git rev-parse 'FETCH_HEAD^{commit}') == "$revision" ]]
git checkout -q --detach "$revision"
git apply "$repo/patches/fcron/0001-native-wake.patch"
autoconf
./configure --prefix="$prefix" --sysconfdir="$etc" --with-spooldir="$spool" \
    --with-piddir="$run" --with-fifodir="$run" --with-run-non-privileged \
    --with-rootname="$user" --with-rootgroup="$group" --with-username="$user" --with-groupname="$group" \
    --without-pam --without-audit --without-selinux --without-sendmail --without-systemdsystemunitdir
make fcron fcrontab files/fcron.conf
mkdir -p "$(dirname "$prefix")"
mkdir "$prefix" "$prefix/bin" "$prefix/sbin"
install -m 755 fcron "$prefix/sbin/"
install -m 755 fcrontab fcronsighup "$prefix/bin/"
install -m 644 LICENSE "$prefix/"
if [[ $1 == --test ]]; then
    install -m 640 files/fcron.conf "$etc/"
else
    mkdir -p /usr/local/bin /usr/local/sbin
    ln -sT "$prefix/bin/fcrontab" /usr/local/bin/fcrontab
    ln -sT "$prefix/sbin/fcron" /usr/local/sbin/fcron
fi
