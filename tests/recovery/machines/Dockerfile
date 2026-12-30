FROM debian:13@sha256:db311a288aef4e4e0a3c2c1de9a948150774c7a16ac449fc117c899faff8902c AS debian
RUN apt-get update && apt-get install --yes --no-install-recommends systemd dbus bzip2 cryptsetup-bin acl attr libcap2-bin && rm -rf /var/lib/apt/lists/*

FROM ubuntu:26.04@sha256:a8417def3fc37c2d8cf513fe69ef871d415a45a27847779fae461c5047710edd AS ubuntu
RUN apt-get update && apt-get install --yes --no-install-recommends systemd dbus bzip2 cryptsetup-bin acl attr libcap2-bin && rm -rf /var/lib/apt/lists/*

FROM archlinux:base@sha256:2ae190ae22928877ca9c8c3b6f4843db3462597fea2c376958402e05715f731c AS arch

FROM fedora:45@sha256:a7d72ba2745b100a3351087472e5ee7b2450af7cf331e7673007e3817612839c AS fedora
RUN dnf install --assumeyes --setopt=install_weak_deps=False systemd dbus-broker bzip2 cryptsetup acl attr libcap && dnf clean all
