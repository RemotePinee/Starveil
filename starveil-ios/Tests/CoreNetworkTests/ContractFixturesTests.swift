@testable import CoreModel
@testable import CoreNetwork
import Foundation
import XCTest

final class ContractFixturesTests: XCTestCase {
    private let expectedFixtures = [
        "v1.ad", "v1.auth", "v1.comment", "v1.danmu", "v1.gbook",
        "v1.main", "v1.topic", "v1.upload", "v1.user", "v1.vod", "v1.zhibo"
    ]

    func testAllElevenContractFixturesExistAndAreValidJson() throws {
        guard let fixturesDir = Bundle.module.url(forResource: "ContractFixtures", withExtension: nil) else {
            XCTFail("Missing ContractFixtures bundle directory")
            return
        }
        for name in expectedFixtures {
            let fileURL = fixturesDir.appendingPathComponent("\(name).json")
            XCTAssertTrue(FileManager.default.fileExists(atPath: fileURL.path), "Missing \(name).json")
            let data = try Data(contentsOf: fileURL)
            let object = try JSONSerialization.jsonObject(with: data)
            XCTAssertTrue(object is [String: Any], "\(name).json must be a JSON object")
        }
    }

    func testTypedDtosDecodeFromContractFixtures() throws {
        guard let fixturesDir = Bundle.module.url(forResource: "ContractFixtures", withExtension: nil) else {
            XCTFail("Missing ContractFixtures bundle directory")
            return
        }
        let userData = try Data(contentsOf: fixturesDir.appendingPathComponent("v1.user.json"))
        let userFixture = try JSONDecoder().decode(UserContractWrapper.self, from: userData)
        XCTAssertEqual(userFixture.orderPost.orderCode, "SP202611160001")
        XCTAssertTrue(userFixture.orderGet.toDomain().isPaid)
        XCTAssertEqual(userFixture.pay.status, 302)
        XCTAssertEqual(userFixture.checkVodTrySee.toDomain().access, .needVIP)
        XCTAssertFalse(userFixture.videoProgressList.list.isEmpty)

        let mainData = try Data(contentsOf: fixturesDir.appendingPathComponent("v1.main.json"))
        let mainFixture = try JSONDecoder().decode(MainContractWrapper.self, from: mainData)
        XCTAssertFalse(mainFixture.featured.vods.isEmpty)
        XCTAssertEqual(mainFixture.startup.bottomTabs?.count, 2)
        XCTAssertEqual(mainFixture.startup.payments?.first?.payment, "alipay")
        XCTAssertEqual(mainFixture.push.count, 3)
        XCTAssertFalse(mainFixture.links.list.isEmpty)

        let authData = try Data(contentsOf: fixturesDir.appendingPathComponent("v1.auth.json"))
        let authFixture = try JSONDecoder().decode(AuthContractWrapper.self, from: authData)
        XCTAssertTrue(authFixture.login.toDomain().isVIP)

        let vodData = try Data(contentsOf: fixturesDir.appendingPathComponent("v1.vod.json"))
        let vodFixture = try JSONDecoder().decode(VodContractWrapper.self, from: vodData)
        XCTAssertEqual(vodFixture.detail.toDomain().id, 101)
        XCTAssertFalse(vodFixture.detail.toDomain().sources.isEmpty)
        XCTAssertFalse(vodFixture.vod.toDomain().list.isEmpty)

        let mainBanner = try JSONDecoder().decode(MainBannerWrapper.self, from: mainData)
        XCTAssertFalse(mainBanner.banner.list.isEmpty)
        XCTAssertFalse(mainBanner.category.list.isEmpty)
    }

    func testCommunityAndCatalogContractFixturesDecodeCleanly() throws {
        let fixturesDir = URL(fileURLWithPath: #filePath)
            .deletingLastPathComponent()
            .deletingLastPathComponent()
            .appendingPathComponent("ContractFixtures")

        let commentData = try Data(contentsOf: fixturesDir.appendingPathComponent("v1.comment.json"))
        let commentFixture = try JSONDecoder().decode(CommentContractWrapper.self, from: commentData)
        XCTAssertFalse(commentFixture.get.toDomain().list.isEmpty)

        let danmuData = try Data(contentsOf: fixturesDir.appendingPathComponent("v1.danmu.json"))
        let danmuFixture = try JSONDecoder().decode(DanmuContractWrapper.self, from: danmuData)
        XCTAssertFalse((danmuFixture.list.list ?? []).isEmpty)

        let topicData = try Data(contentsOf: fixturesDir.appendingPathComponent("v1.topic.json"))
        let topicFixture = try JSONDecoder().decode(TopicContractWrapper.self, from: topicData)
        XCTAssertFalse((topicFixture.topicList.list ?? []).isEmpty)
        XCTAssertFalse(topicFixture.topicDetail.toDomain().vods.isEmpty)

        let liveData = try Data(contentsOf: fixturesDir.appendingPathComponent("v1.zhibo.json"))
        let liveFixture = try JSONDecoder().decode(LiveContractWrapper.self, from: liveData)
        XCTAssertFalse(liveFixture.zhibo.toDomain().items.isEmpty)
    }

    func testSignatureCookieAsciiAndSniffRules() {
        let timeZone = TimeZone(secondsFromGMT: 0) ?? .current
        let sig = ApiSignature(secret: "demo").at(epochSeconds: 1_763_318_400, timeZone: timeZone)
        XCTAssertEqual(sig.apiKey.count, 32)
        XCTAssertEqual(sig.keyTime, "1763318400")
        XCTAssertTrue(KeychainCookieStore.isASCII("abc_123"))
        XCTAssertFalse(KeychainCookieStore.isASCII("中文"))
        XCTAssertEqual(
            ApiClient.sniffFirstURL(in: "var url='https://cdn.example.com/live/1.m3u8?token=abc';"),
            "https://cdn.example.com/live/1.m3u8?token=abc"
        )
    }
}

private struct UserContractWrapper: Decodable {
    let orderPost: CreateOrderDto
    let orderGet: OrderStatusDto
    let pay: PayRedirectDto
    let checkVodTrySee: TrySeeGateDto
    let videoProgressList: ContinueWatchingListDto

    private enum CodingKeys: String, CodingKey {
        case orderPost = "order.post"
        case orderGet = "order.get"
        case pay
        case checkVodTrySee
        case videoProgressList
    }
}

private struct MainContractWrapper: Decodable {
    let featured: FeaturedDto
    let startup: StartupDto
    let push: PushCountDto
    let links: QuickLinkListDto
}

private struct AuthContractWrapper: Decodable {
    let login: AuthUserDto
}

private struct VodContractWrapper: Decodable {
    let detail: VodDetailDto
    let vod: VodPageDto
}

private struct MainBannerWrapper: Decodable {
    let banner: BannerListDto
    let category: CategoryListDto
}

private struct CommentContractWrapper: Decodable {
    let get: CommentPageDto
}

private struct DanmuContractWrapper: Decodable {
    let list: DanmuListDataDto
}

private struct TopicContractWrapper: Decodable {
    let topicList: TopicListDto
    let topicDetail: TopicDetailDto
}

private struct LiveContractWrapper: Decodable {
    let zhibo: LivePageDto
}
