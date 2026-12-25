# bash completion for birdcp
_birdcp() {
  local out
  COMPREPLY=()
  out=$(birdcp __complete "${COMP_WORDS[@]:1:COMP_CWORD}" 2>/dev/null | cut -f1 | grep -v '^:files$')
  # Set only now: bash 3.2 on macOS joins the words above without a space here.
  local IFS=$'\n'
  # With no match here, "-o default" completes file names.
  COMPREPLY=($(compgen -W "$out" -- "${COMP_WORDS[COMP_CWORD]}"))
}
complete -o default -F _birdcp birdcp
