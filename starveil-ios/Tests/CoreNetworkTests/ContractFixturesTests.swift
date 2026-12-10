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
        XCTAssertEqual(userFixture.checkVodTrySee.toDomain().access, .needVIP)
        XCTAssertFalse(userFixture.videoProgressList.list.isEmpty)

        let mainData = try Data(contentsOf: fixturesDir.appendingPathComponent("v1.main.json"))
        let mainFixture = try JSONDecoder().decode(MainContractWrapper.self, from: mainData)
        XCTAssertFalse(mainFixture.featured.vods.isEmpty)
        XCTAssertEqual(mainFixture.startup.payments?.first?.payment, "alipay")
        XCTAssertFalse(mainFixture.links.list.isEmpty)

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
        guard let fixturesDir = Bundle.module.url(forResource: "ContractFixtures", withExtension: nil) else {
            XCTFail("Missing ContractFixtures bundle directory")
            return
        }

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
    }

    func testFormEncodingCookieAsciiAndSniffRules() throws {
        let data = ApiClient.encodeFormFields(["pwd": "a+b&c=d 1"])
        let encoded = try XCTUnwrap(String(data: data, encoding: .utf8))
        XCTAssertEqual(encoded, "pwd=a%2Bb%26c%3Dd%201")
        XCTAssertTrue(KeychainCookieStore.isASCII("abc_123"))
        XCTAssertFalse(KeychainCookieStore.isASCII("中文"))
        XCTAssertEqual(
            ApiClient.sniffFirstURL(in: "var url='https://cdn.example.com/live/1.m3u8?token=abc';"),
            "https://cdn.example.com/live/1.m3u8?token=abc"
        )
    }

    func testKeychainCookieStoreParsesCaseInsensitiveSetCookieHeader() async throws {
        let store = KeychainCookieStore(service: "com.starveil.test.\(UUID().uuidString)", account: "unit")
        let url = try XCTUnwrap(URL(string: "https://api.example.com/api/v1.auth/login"))
        await store.saveResponseCookies(
            headers: ["set-cookie": "PHPSESSID=abc123; Path=/; HttpOnly"],
            url: url
        )
        let header = await store.cookieHeader(for: "api.example.com")
        await store.clearAll()
        XCTAssertEqual(header, "PHPSESSID=abc123")
    }

    func testVersionDtoDecodesAllIOSInstallModes() throws {
        let json = """
        {
          "code": 12,
          "name": "1.2.0",
          "url": "https://cer.iosk.cn/app/starveil",
          "sha256": "",
          "force": true,
          "changelog": "优化播放\\n新增更新",
          "install_mode": "cert_site",
          "source_url": "https://api.example.com/api/v1.main/iosSource.json"
        }
        """
        let dto = try JSONDecoder().decode(VersionDto.self, from: Data(json.utf8))
        let version = dto.toDomain()
        XCTAssertEqual(version.code, 12)
        XCTAssertEqual(version.name, "1.2.0")
        XCTAssertEqual(version.installMode, .certSite)
        XCTAssertTrue(version.force)
        XCTAssertEqual(version.changelogLines, ["优化播放", "新增更新"])
    }
}

private struct UserContractWrapper: Decodable {
    let orderPost: CreateOrderDto
    let orderGet: OrderStatusDto
    let checkVodTrySee: TrySeeGateDto
    let videoProgressList: ContinueWatchingListDto

    private enum CodingKeys: String, CodingKey {
        case orderPost = "order.post"
        case orderGet = "order.get"
        case checkVodTrySee
        case videoProgressList
    }
}

private struct MainContractWrapper: Decodable {
    let featured: FeaturedDto
    let startup: StartupDto
    let links: QuickLinkListDto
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
