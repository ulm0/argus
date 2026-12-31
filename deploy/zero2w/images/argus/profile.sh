# settings of the login shell over SSH (os/zero2w.yml, sshd)
# every login has root's id, so the prompt shows the name that was used
PS1='$USER@\h:\w# '
[ -t 1 ] && [ -n "$SSH_CONNECTION" ] && argus welcome
