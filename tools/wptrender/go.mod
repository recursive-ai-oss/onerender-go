module recursiveai.org/go/onerender/tools/wptrender

go 1.24

require (
	recursiveai.org/go/onehtml v1.1.1
	recursiveai.org/go/onerender v0.0.0
	recursiveai.org/go/onerender/fonts/cjk v0.0.0
)

require (
	recursiveai.org/go/onefont v1.2.0 // indirect
	recursiveai.org/go/oneimage v1.0.0 // indirect
	recursiveai.org/go/onepdf v1.0.1 // indirect
)

replace (
	recursiveai.org/go/onerender => ../..
	recursiveai.org/go/onerender/fonts/cjk => ../../fonts/cjk
)
