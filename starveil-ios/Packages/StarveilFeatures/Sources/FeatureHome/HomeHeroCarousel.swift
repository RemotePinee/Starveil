import Combine
import CoreDesignSystem
import CoreModel
import StarveilData
import SwiftUI

/// JellyGo `HeroBannerView` 1:1 复刻：70% 屏高全出血 + 镜面倒影 + 暗色毛玻璃雾 + Disney+ 双层视差切换 + 氛围光采样。
struct HomeHeroCarousel: View {
    @Environment(\.starveilTheme) private var theme
    let banners: [BannerItem]
    let pullDown: CGFloat
    let scrollOffset: CGFloat
    let viewportSize: CGSize
    let onPlayBanner: (BannerItem) -> Void
    let onInfoBanner: (BannerItem) -> Void

    @State private var indexA = 0
    @State private var indexB = 0
    @State private var aIsCurrent = true
    @State private var dragOffset: CGFloat = 0
    @State private var isTransitioning = false
    @State private var isDragging = false
    @State private var pauseUntil = Date.distantPast
    @State private var isVisible = false
    @State private var ambientOwner = UUID()
    @State private var heldForDetail = false

    private let autoTimer = Timer.publish(every: 6, on: .main, in: .common).autoconnect()

    private var currentItemIndex: Int {
        guard !banners.isEmpty else { return 0 }
        let raw = aIsCurrent ? indexA : indexB
        return min(max(0, raw), banners.count - 1)
    }

    private var heroHeight: CGFloat {
        let vpH = viewportSize.height
        return vpH > 0 ? min(680, max(vpH * 0.70, 480)) : 590
    }

    private var imageHeight: CGFloat {
        (heroHeight * (590.0 / 680.0)).rounded()
    }

    private var effectiveWidth: CGFloat {
        viewportSize.width > 0 ? viewportSize.width : 390
    }

    var body: some View {
        if !banners.isEmpty {
            let safeA = min(indexA, banners.count - 1)
            let safeB = min(indexB, banners.count - 1)
            let norm = min(max(dragOffset / max(effectiveWidth, 1), -1), 1)
            let fadeProg = min(max((abs(norm) - 0.15) / 0.4, 0), 1)
            let dir: CGFloat = norm < 0 ? -1 : 1
            let offsets = ParallaxOffsets(width: effectiveWidth, norm: norm, fadeProg: fadeProg, dir: dir)

            heroStack(safeA: safeA, safeB: safeB, fadeProg: fadeProg, offsets: offsets)
                .frame(maxWidth: .infinity)
                .frame(height: heroHeight + pullDown)
                .offset(y: -pullDown)
                .padding(.bottom, -pullDown)
                .contentShape(Rectangle())
                .onTapGesture { handleInfo(banners[currentItemIndex]) }
                .gesture(banners.count > 1 ? dragGesture : nil)
                .onReceive(autoTimer) { handleAutoTick($0) }
                .onAppear {
                    isVisible = true
                    pushAmbient(for: banners[currentItemIndex])
                }
                .onDisappear {
                    isVisible = false
                    AmbientStore.shared.pop(owner: ambientOwner)
                }
                .onChange(of: currentItemIndex) { idx in
                    if banners.indices.contains(idx) { pushAmbient(for: banners[idx]) }
                }
                .onChange(of: banners.map(\.id)) { _ in
                    indexA = 0
                    indexB = 0
                    aIsCurrent = true
                    dragOffset = 0
                    isTransitioning = false
                    isDragging = false
                    if let first = banners.first { pushAmbient(for: first) }
                }
        }
    }

    private func heroStack(
        safeA: Int,
        safeB: Int,
        fadeProg: CGFloat,
        offsets: ParallaxOffsets
    ) -> some View {
        ZStack(alignment: .bottom) {
            artworkStack(safeA: safeA, safeB: safeB, fadeProg: fadeProg, offsets: offsets)
            if aIsCurrent || isDragging || isTransitioning {
                HeroMetaContent(
                    banner: banners[safeA],
                    titleOffset: aIsCurrent ? offsets.outTitle : offsets.inTitle,
                    btnOffset: aIsCurrent ? offsets.outBtn : offsets.inBtn,
                    onPlay: { onPlayBanner(banners[safeA]) },
                    onInfo: { handleInfo(banners[safeA]) }
                )
                .opacity(Double(aIsCurrent ? 1.0 - fadeProg : fadeProg))
            }
            if !aIsCurrent || isDragging || isTransitioning {
                HeroMetaContent(
                    banner: banners[safeB],
                    titleOffset: aIsCurrent ? offsets.inTitle : offsets.outTitle,
                    btnOffset: aIsCurrent ? offsets.inBtn : offsets.outBtn,
                    onPlay: { onPlayBanner(banners[safeB]) },
                    onInfo: { handleInfo(banners[safeB]) }
                )
                .opacity(Double(aIsCurrent ? fadeProg : 1.0 - fadeProg))
            }
            if banners.count > 1 { dotIndicator }
        }
    }

    private var dragGesture: some Gesture {
        DragGesture(minimumDistance: 20)
            .onChanged { value in
                guard !isTransitioning else { return }
                isDragging = true
                dragOffset = value.translation.width
                let nextIdx = dragOffset < 0
                    ? (currentItemIndex + 1) % banners.count
                    : (currentItemIndex - 1 + banners.count) % banners.count
                if aIsCurrent { indexB = nextIdx } else { indexA = nextIdx }
            }
            .onEnded { value in
                guard !isTransitioning else { return }
                let threshold = effectiveWidth * 0.2
                let velocity = value.predictedEndTranslation.width - value.translation.width
                if abs(dragOffset) > threshold || abs(velocity) > 200 {
                    commitTransition(direction: dragOffset < 0 ? -1 : 1)
                } else {
                    withAnimation(.spring(response: 0.3, dampingFraction: 0.85)) { dragOffset = 0 }
                    DispatchQueue.main.asyncAfter(deadline: .now() + 0.31) { isDragging = false }
                }
                pauseUntil = Date().addingTimeInterval(8)
            }
    }

    private func handleAutoTick(_ now: Date) {
        if AmbientStore.shared.openDetailCount > 0 || BackgroundMotion.shared.isCovered {
            heldForDetail = true
            return
        }
        if heldForDetail {
            heldForDetail = false
            pauseUntil = now.addingTimeInterval(5.5)
            return
        }
        guard isVisible, banners.count > 1, now >= pauseUntil, !isTransitioning, !isDragging else { return }
        commitTransition(direction: -1)
    }

    private func commitTransition(direction: CGFloat) {
        isTransitioning = true
        isDragging = true
        let pending = direction < 0
            ? (currentItemIndex + 1) % banners.count
            : (currentItemIndex - 1 + banners.count) % banners.count

        if dragOffset == 0 {
            if aIsCurrent { indexB = pending } else { indexA = pending }
            dragOffset = direction < 0 ? -1 : 1
            withAnimation(.easeInOut(duration: 0.6)) { dragOffset = direction < 0 ? -effectiveWidth : effectiveWidth }
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.62) { finishTransition() }
            return
        }
        let target = direction < 0 ? -effectiveWidth : effectiveWidth
        let duration = max(0.15, Double(abs(target - dragOffset) / max(effectiveWidth, 1)) * 0.4)
        withAnimation(.easeOut(duration: duration)) { dragOffset = target }
        DispatchQueue.main.asyncAfter(deadline: .now() + duration + 0.02) { finishTransition() }
    }

    private func finishTransition() {
        var tx = Transaction(animation: nil)
        tx.disablesAnimations = true
        withTransaction(tx) {
            aIsCurrent.toggle()
            dragOffset = 0
        }
        isTransitioning = false
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.03) { isDragging = false }
    }

    private func handleInfo(_ banner: BannerItem) {
        StarveilZoomContext.announce(vodId: banner.vodId, sourceId: "hero-info-\(banner.vodId)")
        onInfoBanner(banner)
    }

    private func pushAmbient(for banner: BannerItem) {
        let bannerId = banner.id
        Task {
            guard let palette = await StarveilArtworkAmbient.palette(for: banner.imageURL) else { return }
            guard banners.indices.contains(currentItemIndex), banners[currentItemIndex].id == bannerId else { return }
            if isVisible { AmbientStore.shared.push(palette, owner: ambientOwner) }
        }
    }
}

private extension HomeHeroCarousel {
    var dotIndicator: some View {
        HStack(spacing: 6) {
            ForEach(banners.indices, id: \.self) { idx in
                Capsule()
                    .fill(idx == currentItemIndex ? theme.onImage : theme.onImage.opacity(0.35))
                    .frame(width: idx == currentItemIndex ? 20 : 5, height: 5)
            }
        }
        .animation(.spring(response: 0.3, dampingFraction: 0.8), value: currentItemIndex)
        .padding(.bottom, 18)
    }

    func artworkStack(
        safeA: Int,
        safeB: Int,
        fadeProg: CGFloat,
        offsets: ParallaxOffsets
    ) -> some View {
        ZStack(alignment: .bottom) {
            if aIsCurrent || isDragging || isTransitioning {
                HeroArtworkLayer(
                    urlString: banners[safeA].imageURL,
                    heroHeight: heroHeight,
                    imageHeight: imageHeight,
                    pullDown: pullDown,
                    scrollOffset: scrollOffset,
                    parallaxX: aIsCurrent ? offsets.outBg : offsets.inBg
                )
                .opacity(Double(aIsCurrent ? 1.0 - fadeProg : fadeProg))
            }
            if !aIsCurrent || isDragging || isTransitioning {
                HeroArtworkLayer(
                    urlString: banners[safeB].imageURL,
                    heroHeight: heroHeight,
                    imageHeight: imageHeight,
                    pullDown: pullDown,
                    scrollOffset: scrollOffset,
                    parallaxX: aIsCurrent ? offsets.inBg : offsets.outBg
                )
                .opacity(Double(aIsCurrent ? fadeProg : 1.0 - fadeProg))
            }
            HeroBackdropScrim(height: heroHeight + pullDown)
        }
        .mask {
            LinearGradient(
                stops: [
                    .init(color: theme.onImage, location: 0),
                    .init(color: theme.onImage, location: 0.66),
                    .init(color: theme.heroScrimStart, location: 1)
                ],
                startPoint: .top,
                endPoint: .bottom
            )
        }
        .starveilBackgroundExtension()
    }
}

private struct ParallaxOffsets {
    let outBg: CGFloat
    let outTitle: CGFloat
    let outBtn: CGFloat
    let inBg: CGFloat
    let inTitle: CGFloat
    let inBtn: CGFloat

    init(width: CGFloat, norm: CGFloat, fadeProg: CGFloat, dir: CGFloat) {
        outBg = norm * width * 0.3
        outTitle = norm * width * 0.55
        outBtn = norm * width * 0.7
        inBg = -dir * width * 0.3 * (1.0 - fadeProg)
        inTitle = -dir * width * 0.55 * (1.0 - fadeProg)
        inBtn = -dir * width * 0.7 * (1.0 - fadeProg)
    }
}

/// 海报原图 + 底部镜面倒影（完全对齐 JellyGo `backdropLayer`）。
private struct HeroArtworkLayer: View {
    let urlString: String
    let heroHeight: CGFloat
    let imageHeight: CGFloat
    let pullDown: CGFloat
    let scrollOffset: CGFloat
    let parallaxX: CGFloat

    var body: some View {
        let scrollParallax = scrollOffset * 0.4
        GeometryReader { geo in
            ZStack(alignment: .top) {
                StarveilPosterImage(urlString: urlString, cornerRadius: DesignSpacingToken.none)
                    .offset(x: parallaxX, y: scrollParallax)
                    .frame(width: geo.size.width, height: imageHeight)
                    .clipped()
                    .scaleEffect(y: -1)
                    .offset(y: imageHeight + pullDown)

                StarveilPosterImage(urlString: urlString, cornerRadius: DesignSpacingToken.none)
                    .offset(x: parallaxX, y: scrollParallax)
                    .frame(width: geo.size.width, height: imageHeight + pullDown)
                    .clipped()
            }
        }
        .frame(maxWidth: .infinity)
        .frame(height: heroHeight + pullDown)
        .clipped()
    }
}

/// 暗色渐进毛玻璃雾 + 柔和底黑渐变（完全对齐 JellyGo `gradientOverlay`）。
private struct HeroBackdropScrim: View {
    @Environment(\.starveilTheme) private var theme
    let height: CGFloat

    var body: some View {
        ZStack(alignment: .bottom) {
            Rectangle()
                .fill(.ultraThinMaterial)
                .environment(\.colorScheme, .dark)
                .mask(
                    LinearGradient(
                        stops: [
                            .init(color: theme.heroScrimStart, location: 0.48),
                            .init(color: theme.onImage, location: 0.75)
                        ],
                        startPoint: .top,
                        endPoint: .bottom
                    )
                )

            LinearGradient(
                stops: [
                    .init(color: theme.heroScrimStart, location: 0.65),
                    .init(color: theme.onImageSurface.opacity(0.4), location: 0.82),
                    .init(color: theme.onImageSurface.opacity(0.6), location: 1.0)
                ],
                startPoint: .top,
                endPoint: .bottom
            )
        }
        .frame(maxWidth: .infinity)
        .frame(height: height)
        .allowsHitTesting(false)
    }
}

private struct HeroMetaContent: View {
    @Environment(\.starveilTheme) private var theme
    let banner: BannerItem
    let titleOffset: CGFloat
    let btnOffset: CGFloat
    let onPlay: () -> Void
    let onInfo: () -> Void

    var body: some View {
        VStack(alignment: .center, spacing: 10) {
            Text(banner.title)
                .font(.largeTitle.weight(.heavy))
                .foregroundStyle(theme.onImage)
                .multilineTextAlignment(.center)
                .lineLimit(2)
                .shadow(color: theme.onImageSurface.opacity(0.6), radius: 6, y: 2)
                .frame(maxWidth: 280, alignment: .center)
                .offset(x: titleOffset)

            if !banner.subtitle.isEmpty {
                Text(banner.subtitle)
                    .font(.caption.weight(.medium))
                    .foregroundStyle(theme.onImageFaint)
                    .lineLimit(1)
                    .offset(x: titleOffset)
            }

            HStack(spacing: 10) {
                StarveilCinemaCTAButton("播放", systemImage: "play.fill", horizontalPadding: 52, action: onPlay)

                Button(action: onInfo) {
                    Image(systemName: "info.circle")
                        .font(.title3.weight(.semibold))
                        .foregroundStyle(theme.onImage)
                        .frame(width: 48, height: 48)
                        .background(.ultraThinMaterial, in: Circle())
                        .starveilZoomSource("hero-info-\(banner.vodId)")
                }
                .buttonStyle(.plain)
            }
            .offset(x: btnOffset)
        }
        .padding(.horizontal, 20)
        .padding(.bottom, 38)
        .frame(maxWidth: .infinity, alignment: .center)
    }
}
