#!/usr/bin/env zsh
# NAME: suno
# DESC: Download Suno songs (wav/mp3/mp4/m4a) by URL or straight from the clipboard, with retries and dedupe
# TAGS: MEDIA, WEB, FUN
# DEP: curl, jq, ffmpeg, ffprobe, wl-paste (optional), xclip (optional)
# DEFAULT: off
# VER: 2.1
# DEV: SilverX
# EXAMPLE: suno https://suno.com/s/XXXXXXXX
# EXAMPLE: suno -f mp3 -n my-track          (URL taken from the clipboard)
# | Ported from `SUNO.zsh` (the cookie-free version). The older `suno.zsh`
# | `wget-suno` needed a pasted browser cookie and was dropped.
# |
# | Uses the third-party service sunodownload.io (`SUNO_API` to override).
# | The service answers either with the audio file itself (the raw Suno
# | Opus/MP4 stream, whatever format was asked for) or with JSON that holds a
# | `downloadUrl`. Both are handled. When the file is not already in the
# | requested format it is converted locally with ffmpeg, so a `.wav` is real
# | PCM and a `.mp3` is real MP3. `-f mp4` keeps the stream as delivered.
# |
# | | Option | Meaning |
# | |---|---|
# | | `-f, --format mp3\|wav\|mp4\|m4a` | output format (default wav) |
# | | `-o, --output DIR` | target directory (default `$SUNO_OUTDIR`) |
# | | `-n, --name NAME` | file name (extension added when missing) |
# |
# | Tweakables: `SUNO_OUTDIR` (default `~/Music/suno`), `SUNO_API`, `SUNO_TRIES` (3).
# | An identical existing file is detected by content and never overwritten blindly.

: ${SUNO_OUTDIR:=$HOME/Music/suno}
: ${SUNO_API:=https://sunodownload.io}
: ${SUNO_TRIES:=3}

# suno::bar TEXT COLOR — gray `# ===== [ TEXT ] =====` banner (internal)
suno::bar() { printf '%s# ========= [ %s%s%s ] =========%s\n' "$3" "$2" "$1" "$3" "$4"; }

# suno::urldecode STR — decode %XX escapes (internal)
suno::urldecode() { local s=${1//+/ }; printf '%b' "${s//\%/\\x}"; }

# suno::disposition HEADERFILE — file name from a Content-Disposition header (internal)
suno::disposition() {
  local line v
  line=$(grep -i '^content-disposition:' -- "$1" | tail -n 1 | tr -d '\r')
  [[ -n $line ]] || return 1
  if [[ $line == (#i)*filename\*=UTF-8\'\'* ]]; then
    v=${line#(#i)*filename\*=UTF-8\'\'}; v=${v%%;*}
  elif [[ $line == (#i)*filename=* ]]; then
    v=${line#(#i)*filename=}; v=${v%%;*}; v=${v#\"}; v=${v%\"}
  fi
  [[ -n $v ]] || return 1
  suno::urldecode "$v"
}

# suno::header HEADERFILE NAME — last value of a response header (internal)
suno::header() {
  grep -i "^$2:" -- "$1" | tail -n 1 | sed 's/^[^:]*:[[:space:]]*//' | tr -d '\r'
}

# suno [URL] [-f FMT] [-o DIR] [-n NAME] — download a Suno track (URL from clipboard when omitted)
suno() {
  emulate -L zsh
  setopt extended_glob
  local api=${SUNO_API%/} format=wav outdir=$SUNO_OUTDIR name="" url=""
  local ua="Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Safari/537.36"
  local R= C= O= G= GR= RED= GRN=
  if [[ -t 1 && -z ${NO_COLOR-} ]]; then
    R=$'\e[0m' C=$'\e[36m' O=$'\e[38;5;208m' G=$'\e[32m' GR=$'\e[90m' RED=$'\e[1;31m' GRN=$'\e[1;32m'
  fi
  while (( $# )); do
    case $1 in
      -f|--format) format=$2; shift 2 ;;
      -o|--output) outdir=$2; shift 2 ;;
      -n|--name)   name=$2;   shift 2 ;;
      -h|--help)
        print "usage: suno [suno-url] [-f mp3|wav|mp4|m4a] [-o dir] [-n name]"
        print "  no url -> taken from the clipboard; default dir -> $SUNO_OUTDIR"
        return 0 ;;
      -*) msh::err "suno: unknown flag $1"; return 2 ;;
      *)  url=$1; shift ;;
    esac
  done
  msh::need curl jq || return
  [[ $format == (mp3|wav|mp4|m4a) ]] || { msh::err "suno: bad format '$format' (mp3|wav|mp4|m4a)"; return 2; }
  [[ $format == mp4 ]] || msh::need ffmpeg ffprobe || return
  if [[ -z $url ]]; then
    if (( $+commands[wl-paste] )); then url=$(wl-paste -n 2>/dev/null)
    elif (( $+commands[xclip] )); then url=$(xclip -selection clipboard -o 2>/dev/null)
    fi
    [[ -n $url ]] || { msh::err "suno: no URL given and the clipboard is empty"; return 1; }
  fi
  url=${${url##[[:space:]]#}%%[[:space:]]#}
  [[ $url == http(s|)://(www.|)suno.com/* ]] || { msh::err "suno: not a Suno URL: ${url[1,200]}"; return 1; }
  command mkdir -p -- "$outdir" || return 1

  suno::bar DOWNLOADING "$RED" "$GR" "$R"
  printf '> [DIR]: [%s%s%s]\n> [URL]: [%s%s%s]\n' "$C" "$outdir" "$R" "$C" "$url" "$R"

  # The download URL is single-use, so every retry requests a fresh one.
  local tmp hdr code ctype dl title="" srcname="" attempt=0 ok=0 msg reqfmt=$format
  tmp=$(mktemp "$outdir/.suno.XXXXXX") || return 1
  hdr=$(mktemp "${TMPDIR:-/tmp}/suno-hdr.XXXXXX") || { rm -f -- "$tmp"; return 1; }
  {
    while (( attempt < SUNO_TRIES )); do
      (( attempt++ ))
      # The API may stream the audio itself, so the body goes to a file, never the terminal.
      code=$(curl -sS --connect-timeout 15 --max-time 300 --speed-limit 2048 --speed-time 30 \
        -D "$hdr" -o "$tmp" -w '%{http_code}' "$api/api/suno/download/" \
        -H 'content-type: application/json' -H "origin: $api" -H "referer: $api/en/" -H "user-agent: $ua" \
        --data-raw "$(jq -nc --arg u "$url" --arg f "$reqfmt" '{url:$u,format:$f}')" 2>/dev/null) || code=000
      ctype=$(suno::header "$hdr" content-type)

      if [[ $ctype == (#i)*json* ]]; then
        msg=$(jq -r '.error // .message // empty' "$tmp" 2>/dev/null)
        if [[ $code != 2* || $(jq -r '.success // false' "$tmp" 2>/dev/null) != true ]]; then
          if [[ $code == (429|4??) ]]; then
            msh::err "suno: API refused (HTTP $code): ${msg:-$(head -c 300 -- "$tmp")}"; return 1
          fi
          msh::warn "suno: API error (HTTP $code, $attempt/$SUNO_TRIES): ${msg:-$(head -c 300 -- "$tmp")}"
          sleep 2; continue
        fi
        dl=$(jq -r '.downloadUrl // empty' "$tmp")
        title=$(jq -r '.title // empty' "$tmp")
        srcname=$(jq -r '.filename // empty' "$tmp")
        [[ -n $dl ]] || { msh::err "suno: API answered without a downloadUrl"; return 1; }
        if [[ $dl != http(s|)://* ]]; then
          [[ $dl == /* ]] && dl="$api$dl" || dl="$api/$dl"
        fi
        # --speed-limit/--speed-time only kills stalls, never a slow but active download.
        if curl -fL --progress-bar --connect-timeout 30 --speed-limit 2048 --speed-time 30 \
             "$dl" -H "referer: $api/en/" -H "user-agent: $ua" -o "$tmp"; then
          ok=1; break
        fi
        # Suno's CDN refuses the video for many tracks; the raw audio stream is MP4 too.
        if [[ $reqfmt == mp4 ]]; then
          msh::warn "suno: no video on Suno's CDN, saving the audio stream as .mp4"
          reqfmt=m4a; (( attempt-- )); continue
        fi
        msh::warn "suno: download stalled ($attempt/$SUNO_TRIES)"
      elif [[ $code == 2* && -s $tmp ]]; then
        srcname=$(suno::disposition "$hdr")
        ok=1; break
      elif [[ $code == 000 ]]; then
        msh::warn "suno: request failed or stalled ($attempt/$SUNO_TRIES)"
      elif [[ $code == (429|4??) ]]; then
        msh::err "suno: API refused (HTTP $code)"; return 1
      else
        msh::warn "suno: HTTP $code ($attempt/$SUNO_TRIES)"
      fi
      sleep 2
    done
    (( ok )) || { msh::err "suno: giving up after $SUNO_TRIES attempts"; return 1; }

    if (( $+commands[ffprobe] )) && ! ffprobe -v error -show_entries format=format_name \
         -of csv=p=0 -- "$tmp" >/dev/null 2>&1; then
      msh::err "suno: the service sent something that is not audio ($(file -b -- "$tmp" 2>/dev/null | cut -c1-60))"
      return 1
    fi

    [[ -n $title ]] || title=${${srcname:t}%.*}
    [[ -n $title ]] || title=${${url%%\?*}:t}
    title=${${title//\//-}//$'\n'/ }

    # Convert unless the stream already is the requested format.
    local fmtname codec
    fmtname=$(ffprobe -v error -show_entries format=format_name -of csv=p=0 -- "$tmp" 2>/dev/null)
    codec=$(ffprobe -v error -select_streams a:0 -show_entries stream=codec_name -of csv=p=0 -- "$tmp" 2>/dev/null)
    local need=1
    case $format in
      mp4) need=0 ;;
      wav) [[ $fmtname == wav ]] && need=0 ;;
      mp3) [[ $fmtname == mp3 ]] && need=0 ;;
      m4a) [[ $fmtname == *mp4* && $codec == aac ]] && need=0 ;;
    esac
    if (( need )); then
      local conv="$tmp.$format"
      local -a enc
      case $format in
        wav) enc=(-c:a pcm_s16le) ;;
        mp3) enc=(-c:a libmp3lame -q:a 0) ;;
        m4a) enc=(-c:a aac -b:a 256k) ;;
      esac
      printf '> [CONVERT]: %s%s%s -> %s%s%s\n' "$G" "${codec:-?}" "$R" "$G" "$format" "$R"
      if ! ffmpeg -nostdin -hide_banner -loglevel error -y -i "$tmp" -vn -map_metadata 0 "${enc[@]}" "$conv"; then
        rm -f -- "$conv"; msh::err "suno: ffmpeg conversion to $format failed"; return 1
      fi
      command mv -f -- "$conv" "$tmp"
    fi

    local out
    if [[ -n $name ]]; then
      [[ $name == *.(mp3|wav|mp4|m4a) ]] && out=$name || out="$name.$format"
    else
      out="$title.$format"
    fi

    local mmss='--:--' dur bytes hsize
    dur=$(ffprobe -v quiet -show_entries format=duration -of csv=p=0 -- "$tmp" 2>/dev/null)
    [[ -n $dur ]] && mmss=$(awk -v d="$dur" 'BEGIN{s=int(d+0.5);printf "%02d:%02d",int(s/60),s%60}')
    bytes=$(stat -c %s -- "$tmp" 2>/dev/null)
    hsize=$(numfmt --to=iec --suffix=B "${bytes:-0}" 2>/dev/null || print -r -- "${bytes}B")
    printf '> [FILE]: %s%s%s / [%s%s%s] / [%s%s%s] / [%s%s%s]\n' \
      "$O" "$out" "$R" "$G" "$mmss" "$R" "$G" "$hsize" "$R" "$G" "$format" "$R"

    local stem=${out%.*} ext=${out##*.} cand="$outdir/$out" dup="" k=0 final=""
    while [[ -e $cand ]]; do
      if cmp -s -- "$tmp" "$cand"; then dup=$cand; break; fi
      (( k++ )); cand="$outdir/$stem-($k).$ext"
    done
    if [[ -n $dup ]]; then
      if msh::confirm "This exact file already exists. Keep a second copy?"; then
        local n=1 save="$outdir/$stem-(1).$ext"
        while [[ -e $save ]]; do (( n++ )); save="$outdir/$stem-($n).$ext"; done
        command mv -- "$tmp" "$save"; final=$save
      else
        final=$dup
      fi
    else
      command mv -- "$tmp" "$cand"; final=$cand
    fi
    [[ ${final:t} != "$out" ]] && printf '> [SAVED]: %s%s%s\n' "$O" "${final:t}" "$R"
    suno::bar COMPLETE "$GRN" "$GR" "$R"
  } always {
    rm -f -- "$tmp" "$hdr"
  }
}
