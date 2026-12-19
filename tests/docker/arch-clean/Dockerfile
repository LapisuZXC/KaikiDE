FROM archlinux:latest

RUN pacman -Syu --noconfirm && \
    pacman -S --noconfirm --needed base-devel go git sudo fontconfig util-linux && \
    pacman -Scc --noconfirm

RUN useradd -m -G wheel -s /bin/bash kaiki && \
    printf 'kaiki ALL=(ALL) NOPASSWD: ALL\n' > /etc/sudoers.d/kaiki && \
    chmod 0440 /etc/sudoers.d/kaiki

RUN git clone --depth=1 https://github.com/ohmybash/oh-my-bash.git /opt/oh-my-bash-mirror

RUN sed -i '/^\[options\]/a DisableDownloadTimeout' /etc/pacman.conf

USER kaiki
WORKDIR /home/kaiki
