set -e; l=$1
node render.mjs $l full
ffmpeg -v error -y -framerate 60 -i out/f-$l/%05d.jpg -i out/audio.wav -af "volume=-1.2dB,alimiter=limit=0.84:level=false,aresample=48000" -vf "scale=out_color_matrix=bt709:out_range=tv,format=yuv420p" -c:v libx264 -preset medium -crf 17 -colorspace bt709 -color_primaries bt709 -color_trc bt709 -c:a aac -b:a 256k -movflags +faststart -t 24 out/nido-promo-$l.mp4
ffprobe -v error -show_entries stream=codec_name,width,height,r_frame_rate,nb_frames,duration -of compact out/nido-promo-$l.mp4; ls -la out/nido-promo-$l.mp4
ffmpeg -hide_banner -nostats -i out/nido-promo-$l.mp4 -af ebur128=peak=true -f null - 2>&1 | tail -12 | grep -E "I:|Peak:"
