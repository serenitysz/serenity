package sample

import logger "log" // want `package "log" is disallowed by configuration`

func warn(message string) { logger.Println(message) }
