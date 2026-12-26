package model

var Version = "0.10.0-beta.1"

func UserAgent() string { return "waffle/" + Version }
