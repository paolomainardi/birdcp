#compdef birddrop
_birddrop() {
  local -a out
  out=("${(@f)$(birddrop __complete "${(@)words[2,CURRENT]}" 2>/dev/null)}")
  [[ -n $out[1] ]] || return 1
  if [[ $out[1] == :files ]]; then
    _files
    return
  fi
  out=("${(@)out/$'\t'/:}")
  _describe birddrop out
}
if [[ $funcstack[1] == _birddrop ]]; then
  _birddrop "$@"
else
  compdef _birddrop birddrop
fi
