package eve

import "context"

type NoArgs struct{}

func (t *Tools) ServerStatus(ctx context.Context, in NoArgs) (any, error) {
	return run(ctx, t, in, eveServerStatus)
}

func (t *Tools) AuthStatus(ctx context.Context, in NoArgs) (any, error) {
	return run(ctx, t, in, eveAuthStatus)
}

func (t *Tools) AuthLogout(ctx context.Context, in NoArgs) (any, error) {
	return run(ctx, t, in, eveAuthLogout)
}

func (t *Tools) CharacterOverview(ctx context.Context, in NoArgs) (any, error) {
	return run(ctx, t, in, eveCharacterOverview)
}

func (t *Tools) AssetsList(ctx context.Context, in AssetsListIn) (any, error) {
	return run(ctx, t, in, eveAssetsList)
}

func (t *Tools) AssetsFind(ctx context.Context, in AssetsFindIn) (any, error) {
	return run(ctx, t, in, eveAssetsFind)
}

func (t *Tools) AssetsBlueprints(ctx context.Context, in AssetsBlueprintsIn) (any, error) {
	return run(ctx, t, in, eveAssetsBlueprints)
}

func (t *Tools) CharacterSkills(ctx context.Context, in CharacterSkillsIn) (any, error) {
	return run(ctx, t, in, eveCharacterSkills)
}

func (t *Tools) CharacterSkillQueue(ctx context.Context, in NoArgs) (any, error) {
	return run(ctx, t, in, eveCharacterSkillQueue)
}

func (t *Tools) CharacterClones(ctx context.Context, in NoArgs) (any, error) {
	return run(ctx, t, in, eveCharacterClones)
}

func (t *Tools) CharacterStandings(ctx context.Context, in CharacterStandingsIn) (any, error) {
	return run(ctx, t, in, eveCharacterStandings)
}

func (t *Tools) CorpOverview(ctx context.Context, in NoArgs) (any, error) {
	return run(ctx, t, in, eveCorpOverview)
}

func (t *Tools) CorpAssetsList(ctx context.Context, in CorpAssetsListIn) (any, error) {
	return run(ctx, t, in, eveCorpAssetsList)
}

func (t *Tools) CorpAssetsFind(ctx context.Context, in CorpAssetsFindIn) (any, error) {
	return run(ctx, t, in, eveCorpAssetsFind)
}

func (t *Tools) CorpBlueprints(ctx context.Context, in CorpBlueprintsIn) (any, error) {
	return run(ctx, t, in, eveCorpBlueprints)
}

func (t *Tools) CorpWallet(ctx context.Context, in CorpWalletIn) (any, error) {
	return run(ctx, t, in, eveCorpWallet)
}

func (t *Tools) CorpIndustryJobs(ctx context.Context, in CorpIndustryJobsIn) (any, error) {
	return run(ctx, t, in, eveCorpIndustryJobs)
}

func (t *Tools) CorpMining(ctx context.Context, in CorpMiningIn) (any, error) {
	return run(ctx, t, in, eveCorpMining)
}

func (t *Tools) CorpOrders(ctx context.Context, in CorpOrdersIn) (any, error) {
	return run(ctx, t, in, eveCorpOrders)
}

func (t *Tools) CorpContracts(ctx context.Context, in CorpContractsIn) (any, error) {
	return run(ctx, t, in, eveCorpContracts)
}

func (t *Tools) CorpKillmails(ctx context.Context, in CorpKillmailsIn) (any, error) {
	return run(ctx, t, in, eveCorpKillmails)
}

func (t *Tools) CorpStructures(ctx context.Context, in CorpStructuresIn) (any, error) {
	return run(ctx, t, in, eveCorpStructures)
}

func (t *Tools) CorpMembers(ctx context.Context, in CorpMembersIn) (any, error) {
	return run(ctx, t, in, eveCorpMembers)
}

func (t *Tools) IndustryJobs(ctx context.Context, in IndustryJobsIn) (any, error) {
	return run(ctx, t, in, eveIndustryJobs)
}

func (t *Tools) IndustryPlanets(ctx context.Context, in IndustryPlanetsIn) (any, error) {
	return run(ctx, t, in, eveIndustryPlanets)
}

func (t *Tools) IndustryMining(ctx context.Context, in IndustryMiningIn) (any, error) {
	return run(ctx, t, in, eveIndustryMining)
}

func (t *Tools) MarketPrice(ctx context.Context, in MarketPriceIn) (any, error) {
	return run(ctx, t, in, eveMarketPrice)
}

func (t *Tools) MarketOrders(ctx context.Context, in MarketOrdersIn) (any, error) {
	return run(ctx, t, in, eveMarketOrders)
}

func (t *Tools) MarketContracts(ctx context.Context, in MarketContractsIn) (any, error) {
	return run(ctx, t, in, eveMarketContracts)
}

func (t *Tools) MailList(ctx context.Context, in MailListIn) (any, error) {
	return run(ctx, t, in, eveMailList)
}

func (t *Tools) MailRead(ctx context.Context, in MailReadIn) (any, error) {
	return run(ctx, t, in, eveMailRead)
}

func (t *Tools) SocialNotifications(ctx context.Context, in SocialNotificationsIn) (any, error) {
	return run(ctx, t, in, eveSocialNotifications)
}

func (t *Tools) SocialKillmails(ctx context.Context, in SocialKillmailsIn) (any, error) {
	return run(ctx, t, in, eveSocialKillmails)
}

func (t *Tools) FittingList(ctx context.Context, in FittingListIn) (any, error) {
	return run(ctx, t, in, eveFittingList)
}

func (t *Tools) CalendarList(ctx context.Context, in CalendarListIn) (any, error) {
	return run(ctx, t, in, eveCalendarList)
}

func (t *Tools) UniverseSearch(ctx context.Context, in UniverseSearchIn) (any, error) {
	return run(ctx, t, in, eveUniverseSearch)
}

func (t *Tools) UniverseItem(ctx context.Context, in UniverseItemIn) (any, error) {
	return run(ctx, t, in, eveUniverseItem)
}

func (t *Tools) UniverseSystem(ctx context.Context, in UniverseSystemIn) (any, error) {
	return run(ctx, t, in, eveUniverseSystem)
}

func (t *Tools) UniverseRoute(ctx context.Context, in UniverseRouteIn) (any, error) {
	return run(ctx, t, in, eveUniverseRoute)
}

func (t *Tools) UniverseHotspots(ctx context.Context, in UniverseHotspotsIn) (any, error) {
	return run(ctx, t, in, eveUniverseHotspots)
}

func (t *Tools) WalletHistory(ctx context.Context, in WalletHistoryIn) (any, error) {
	return run(ctx, t, in, walletHistory)
}

func (t *Tools) CalendarRespond(ctx context.Context, in CalendarRespondIn) (any, error) {
	return run(ctx, t, in, eveCalendarRespond)
}

func (t *Tools) ContactsSet(ctx context.Context, in ContactsSetIn) (any, error) {
	return run(ctx, t, in, eveContactsSet)
}

func (t *Tools) ContactsDelete(ctx context.Context, in ContactsDeleteIn) (any, error) {
	return run(ctx, t, in, eveContactsDelete)
}

func (t *Tools) FittingSave(ctx context.Context, in FittingSaveIn) (any, error) {
	return run(ctx, t, in, eveFittingSave)
}

func (t *Tools) FittingDelete(ctx context.Context, in FittingDeleteIn) (any, error) {
	return run(ctx, t, in, eveFittingDelete)
}

func (t *Tools) MailMark(ctx context.Context, in MailMarkIn) (any, error) {
	return run(ctx, t, in, eveMailMark)
}

func (t *Tools) MailDelete(ctx context.Context, in MailDeleteIn) (any, error) {
	return run(ctx, t, in, eveMailDelete)
}

func (t *Tools) MailSend(ctx context.Context, in MailSendIn) (any, error) {
	return run(ctx, t, in, eveMailSend)
}

func (t *Tools) MailCompose(ctx context.Context, in MailComposeIn) (any, error) {
	return run(ctx, t, in, eveMailCompose)
}

func (t *Tools) UISetWaypoint(ctx context.Context, in UISetWaypointIn) (any, error) {
	return run(ctx, t, in, eveUISetWaypoint)
}

func (t *Tools) UIOpenWindow(ctx context.Context, in UIOpenWindowIn) (any, error) {
	return run(ctx, t, in, eveUIOpenWindow)
}
