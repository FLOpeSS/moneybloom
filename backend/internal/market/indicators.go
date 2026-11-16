package market

// Indicator ids MoneyBloom exposes. Providers map these to their own codes.
// Order here is display order.
const (
	IndGDP            = "gdp"
	IndGDPGrowth      = "gdp_growth"
	IndGDPPerCapita   = "gdp_pc"
	IndInflation      = "inflation"
	IndUnemployment   = "unemployment"
	IndPolicyRate     = "policy_rate"
	IndDebt           = "debt"
	IndCurrentAccount = "current_account"
	IndExports        = "exports"
	IndReserves       = "reserves"
	IndPopulation     = "population"

	IndLifeExpectancy = "life_expectancy"
	IndUrban          = "urban"
	IndInternet       = "internet"
	IndElectricity    = "electricity"
	IndGini           = "gini"
	IndDensity        = "density"
	IndLandArea       = "land_area"
	IndMilitaryGDP    = "military_gdp"
	IndArmedForces    = "armed_forces"
	IndHomicide       = "homicide"

	IndDemocracy    = "democracy"
	IndPressFreedom = "press_freedom"
	IndCorruption   = "corruption"
	IndHDI          = "hdi"
	IndRegime       = "regime"
)

var Indicators = []IndicatorMeta{
	{ID: IndGDP, Title: "GDP", Units: "US$", Freq: "annual", Category: "economy"},
	{ID: IndGDPGrowth, Title: "Real GDP growth", Units: "%", Freq: "annual", Category: "economy"},
	{ID: IndGDPPerCapita, Title: "GDP per capita", Units: "US$", Freq: "annual", Category: "economy"},
	{ID: IndInflation, Title: "Inflation (CPI)", Units: "%", Freq: "annual", Category: "economy"},
	{ID: IndUnemployment, Title: "Unemployment", Units: "%", Freq: "annual", Category: "economy"},
	{ID: IndPolicyRate, Title: "Policy rate", Units: "%", Freq: "monthly", Category: "economy"},
	{ID: IndDebt, Title: "Government debt", Units: "% of GDP", Freq: "annual", Category: "economy"},
	{ID: IndCurrentAccount, Title: "Current account", Units: "% of GDP", Freq: "annual", Category: "economy"},
	{ID: IndExports, Title: "Exports", Units: "% of GDP", Freq: "annual", Category: "economy"},
	{ID: IndReserves, Title: "FX reserves", Units: "US$", Freq: "annual", Category: "economy"},

	{ID: IndPopulation, Title: "Population", Units: "people", Freq: "annual", Category: "people"},
	{ID: IndDensity, Title: "Population density", Units: "per km²", Freq: "annual", Category: "people"},
	{ID: IndLifeExpectancy, Title: "Life expectancy", Units: "years", Freq: "annual", Category: "people"},
	{ID: IndUrban, Title: "Urban population", Units: "%", Freq: "annual", Category: "people"},
	{ID: IndInternet, Title: "Internet users", Units: "%", Freq: "annual", Category: "people"},
	{ID: IndElectricity, Title: "Access to electricity", Units: "%", Freq: "annual", Category: "people"},
	{ID: IndGini, Title: "Inequality (Gini)", Units: "index", Freq: "annual", Category: "people"},
	{ID: IndLandArea, Title: "Land area", Units: "km²", Freq: "annual", Category: "people"},

	{ID: IndMilitaryGDP, Title: "Military spending", Units: "% of GDP", Freq: "annual", Category: "security"},
	{ID: IndArmedForces, Title: "Armed forces personnel", Units: "people", Freq: "annual", Category: "security"},
	{ID: IndHomicide, Title: "Homicide rate", Units: "per 100k", Freq: "annual", Category: "security"},

	// governance indices (Our World in Data republishing V-Dem, RSF, TI, UNDP)
	{ID: IndRegime, Title: "Political regime", Units: "regime", Freq: "annual", Category: "governance"}, // 0 closed autocracy, 1 electoral autocracy, 2 electoral democracy, 3 liberal democracy
	{ID: IndDemocracy, Title: "Electoral democracy (V-Dem)", Units: "0–1", Freq: "annual", Category: "governance"},
	{ID: IndPressFreedom, Title: "Press freedom (RSF)", Units: "0–100", Freq: "annual", Category: "governance"},
	{ID: IndCorruption, Title: "Corruption perceptions (TI)", Units: "0–100", Freq: "annual", Category: "governance"},
	{ID: IndHDI, Title: "Human development (UNDP)", Units: "0–1", Freq: "annual", Category: "people"},
}

// IndicatorByID returns the metadata for an id.
func IndicatorByID(id string) (IndicatorMeta, bool) {
	for _, m := range Indicators {
		if m.ID == id {
			return m, true
		}
	}
	return IndicatorMeta{}, false
}
