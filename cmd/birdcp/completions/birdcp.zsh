#compdef birdcp
_birdcp() {
  local line name files=1 ret=1
  local -a out
  for line in "${(@f)$(birdcp __complete "${(@)words[2,CURRENT]}" 2>/dev/null)}"; do
    if [[ $line == :files ]]; then
      files=0
    elif [[ -n $line ]]; then
      # _describe splits at the first ":", so the one in the name is escaped.
      name=${line%%$'\t'*}
      out+=("${name//:/\\:}:${line#*$'\t'}")
    fi
  done
  (( $#out )) && _describe birdcp out && ret=0
  (( files )) || { _files && ret=0 }
  return ret
}
if [[ $funcstack[1] == _birdcp ]]; then
  _birdcp "$@"
else
  compdef _birdcp birdcp
fi
