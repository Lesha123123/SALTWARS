package main

import "contour/sim"

const encyclopediaPath = "/api/encyclopedia"

func encyclopediaData() sim.EncyclopediaDocument { return sim.Encyclopedia(appVersion) }
