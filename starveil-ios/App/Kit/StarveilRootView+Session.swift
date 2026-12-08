import FeatureHome
import FeaturePay
import FeatureUser
import SwiftUI

extension StarveilRootView {
    func refreshProfileAvatar() async {
        guard let cached = await repositories?.session.cachedUser() else {
            profileBadge = HomeProfileBadge()
            return
        }
        profileBadge = HomeProfileBadge(isLoggedIn: true, avatarURL: cached.avatarURL)
        switch await repositories?.user.fetchDetail() {
        case let .success(live):
            profileBadge = HomeProfileBadge(isLoggedIn: true, avatarURL: live.avatarURL)
        case let .failure(error) where error.isUnauthorized:
            await repositories?.session.logout()
            profileBadge = HomeProfileBadge()
        default:
            break
        }
    }

    var searchTabDestination: some View {
        NavigationStack {
            SearchScreen(
                hotKeywords: config.searchHot,
                repository: repositories?.discovery,
                isTab: true
            ) { vodId in
                openVodDetail(vodId)
            }
        }
    }

    func payDestination(orderCode: String? = nil) -> some View {
        PayScreen(
            viewModel: repositories.map {
                PayViewModel(
                    repository: $0.pay,
                    userRepository: $0.user,
                    payments: config.payments,
                    initialOrderCode: orderCode
                )
            }
        )
    }

    var profileDestination: some View {
        UserScreen(
            repository: repositories?.user,
            sessionRepository: repositories?.session,
            memberEnabled: config.memberEnabled,
            shortplayConfig: config.shortplay,
            actions: UserNavigationActions(
                onOpenPay: { navContainer.homeNav.push(.pay()) },
                onSelectVod: { navContainer.homeNav.push(.detail(vodId: $0)) },
                onSelectHistory: { openHistoryItem($0) }
            )
        )
    }
}
