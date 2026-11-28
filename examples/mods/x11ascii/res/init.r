command=x11
exec=src/x11ascii
terminal=1
build=cd src && go build -o x11ascii .
auto_build=1
project=wall
project_x=5
project_y=5
project_cols=40
project_rows=20
project_args=-source x11 -display :0 -w 40 -h 20 -fps 10 -resize-term=false -v=false
