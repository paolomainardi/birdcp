# bash completion for birddrop
_birddrop() {
  local out
  COMPREPLY=()
  out=$(birddrop __complete "${COMP_WORDS[@]:1:COMP_CWORD}" 2>/dev/null | cut -f1)
  # With no reply, "-o default" completes file names.
  [ "$out" = ":files" ] && return
  # Set only now: bash 3.2 on macOS joins the words above without a space here.
  local IFS=$'\n'
  COMPREPLY=($(compgen -W "$out" -- "${COMP_WORDS[COMP_CWORD]}"))
}
complete -o default -F _birddrop birddrop
