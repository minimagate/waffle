package model

var Version = "0.10.0-beta.2"

func UserAgent() string { return "waffle/" + Version }
