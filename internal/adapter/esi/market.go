package esi

type MarketOrder struct {
	Buy          bool
	Price        float64
	VolumeRemain int
	MinVolume    int
	LocationID   int
	SystemID     int
	// Range is how far a buy order reaches: "station", "solarsystem", "region" or a number of jumps.
	Range string
}

type OrderBook struct {
	Orders     []MarketOrder
	Incomplete bool
	DataAge    string
}
