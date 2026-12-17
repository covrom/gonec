all : parser.go

parser.go : parser.y
	goyacc -o $@ $<
