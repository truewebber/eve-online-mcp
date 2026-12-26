package esi

// MarketOrder is one order of a region's order book.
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

// OrderBook is the orders of one item in one region.
type OrderBook struct {
	Orders []MarketOrder
	// Incomplete is true when ESI has more pages of orders than were read.
	Incomplete bool
	DataAge    string
}
