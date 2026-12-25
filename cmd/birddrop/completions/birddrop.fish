# fish completion for birddrop
function __birddrop_complete
    set -l words (commandline -opc)
    set -e words[1]
    set -l current (commandline -ct)
    set -l out (birddrop __complete $words "$current" 2>/dev/null)
    if test "$out[1]" = ":files"
        __fish_complete_path "$current"
    else
        printf '%s\n' $out
    end
end
complete -c birddrop -f -a '(__birddrop_complete)'
