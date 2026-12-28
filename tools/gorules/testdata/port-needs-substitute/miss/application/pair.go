package application

type Sink interface{ Put(v int) }

type fileSink struct{}

func (fileSink) Put(v int) {}

type memSink struct{}

func (memSink) Put(v int) {}
