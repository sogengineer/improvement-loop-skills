package param

func New(s interface{ Save() error }) bool { return s != nil }
