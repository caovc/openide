module github.com/caovc/openide/integrations/r/language

go 1.26.0

require (
	github.com/caovc/openide/integrations v0.0.0
	github.com/go-zeromq/zmq4 v0.17.0
)

replace github.com/caovc/openide/integrations => ../..

require (
	github.com/go-zeromq/goczmq/v4 v4.2.2 // indirect
	golang.org/x/sync v0.7.0 // indirect
	golang.org/x/text v0.15.0 // indirect
)
