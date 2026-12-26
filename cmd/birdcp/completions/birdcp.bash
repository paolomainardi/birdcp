# bash completion for birdcp
_birdcp() {
  local line
  COMPREPLY=()
  # The names of folders come from other devices. They are added one by one and
  # quoted, because compgen -W would run a command inside them.
  while IFS= read -r line; do
    line=${line%%$'\t'*}
    [[ -z $line || $line == :files ]] || COMPREPLY+=("$(printf '%q' "$line")")
  done < <(birdcp __complete "${COMP_WORDS[@]:1:COMP_CWORD}" 2>/dev/null)
  # A file name follows the ":" when the output of a command is sent.
  [[ " ${COMP_WORDS[*]} " != *" - "* ]] || compopt -o nospace 2>/dev/null
  # With no match here, "-o default" completes file names.
}
complete -o default -F _birdcp birdcp
