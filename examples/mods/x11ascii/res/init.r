command=x11
exec=src/x11ascii
build=cd src && go build -o x11ascii .
auto_build=1
project=wall
project_input=1
project_x=5
project_y=5
project_cols=40
project_rows=20
project_args=-source x11 -w 40 -h 20 -fps 10 -resize-term=false -keybar=0 -mouse=false -input -forceinput -v=false
