import Foundation

func expect(_ condition: Bool, _ message: String) {
    guard condition else { fatalError(message) }
    print("PASS", message)
}

let hash = String(repeating: "Ba", count: 20)
let terms = """
<license id="sample-license" type="text">First &amp; second

  final paragraph.</license>
"""
let toolsFile = "platform-tools_r12.3.0-darwin.zip"
let emulatorFile = "emulator-darwin_aarch64-4444.zip"
let imageFile = "arm64-v8a-36.1_r02.zip"

func archive(_ name: String, _ host: String = "") -> String {
    """
    <archive><complete><size>1950000000</size>
    <checksum type="sha1">\(hash)</checksum><url>\(name)</url></complete>
    <patches><patch><url>unused.zip</url><size>1</size></patch></patches>
    \(host)</archive>
    """
}

func item(_ id: String, _ archives: String, channel: Int = 0) -> String {
    let suffix = id == "platform-tools" ? "<minor>3</minor><micro>0</micro>" : ""
    return """
    <remotePackage path="\(id)">
      <revision><major>12</major>\(suffix)</revision>
      <uses-license ref="sample-license"/><channelRef ref="channel-\(channel)"/>
      <archives>\(archives)</archives>
    </remotePackage>
    """
}

let mac = "<host-os>macosx</host-os>"
let arm = "<host-arch>aarch64</host-arch>"
let tools = item("platform-tools", archive("other.zip", "<host-os>linux</host-os>") + archive(toolsFile, mac))
let emulator = item("emulator", archive("intel.zip", mac + "<host-arch>x64</host-arch>") + archive(emulatorFile, mac + arm))
let image = item("system-images;android-36.1;google_apis_playstore;arm64-v8a", archive(imageFile))
let repository = """
<sdk:sdk-repository xmlns:sdk="urn:test">
\(terms)
\(item("platform-tools", archive("preview.zip", mac), channel: 2))
\(tools)\(emulator)
</sdk:sdk-repository>
"""
let images = "<sdk-sys-img>\(terms)\(image)</sdk-sys-img>"

func parse(_ repo: String, _ imgs: String) throws -> [SDKPackage] {
    try SDKManifest.parse(repository: Data(repo.utf8), images: Data(imgs.utf8))
}

func reject(_ message: String, repo: String = repository, imgs: String = images) {
    do { _ = try parse(repo, imgs); fatalError("accepted " + message) }
    catch { print("PASS reject", message) }
}

let packages = try parse(repository, images)
expect(packages.map(\.part) == SDKPart.allCases, "ordered components")
expect(packages.map(\.version) == ["12.3.0", "12", "12"], "stables, numerical version and single-component revision")
expect(packages.allSatisfy { $0.sha1 == hash.lowercased() && $0.size == 1950000000 }, "complete rather than patch")
expect(packages.allSatisfy { $0.licenseID == "sample-license" && $0.licenseText == "First & second\n\n  final paragraph." }, "preserve full license text")
let prefix = "https://dl.google.com/android/repository/"
expect(packages.map { $0.url.absoluteString } == [prefix + toolsFile, prefix + emulatorFile, prefix + "sys-img/google_apis_playstore/" + imageFile], "official HTTPS origins")
reject("missing stable", repo: repository.replacingOccurrences(of: tools, with: ""))
reject("ambiguous stable", repo: repository.replacingOccurrences(of: tools, with: tools + tools))
reject("missing arm64", repo: repository.replacingOccurrences(of: arm, with: ""))
reject("incorrect image ABI", imgs: images.replacingOccurrences(of: "arm64-v8a", with: "x86_64"))
reject("unresolved license", imgs: images.replacingOccurrences(of: terms, with: ""))
reject("duplicate license", imgs: images.replacingOccurrences(of: terms, with: terms + terms))
reject("empty size", imgs: images.replacingOccurrences(of: "1950000000", with: ""))
reject("invalid digest", imgs: images.replacingOccurrences(of: hash, with: String(repeating: "x", count: 40)))
reject("invalid checksum type", imgs: images.replacingOccurrences(of: "sha1", with: "md5"))
reject("external entity", imgs: "<!DOCTYPE sdk-sys-img [<!ENTITY warning SYSTEM 'file:///invalid'>]>" + images)
reject("invalid archive host", repo: repository.replacingOccurrences(of: mac, with: "<host-os>windows</host-os>"))
reject("wrong emulator build", repo: repository.replacingOccurrences(of: emulatorFile, with: "emulator-darwin_x64-4444.zip"))
for name in ["../file.zip", "https://example.org/other.zip", "//example.org/other.zip", "%2E%2E/file.zip", "archive.zip?q=x"] {
    reject("invalid filename " + name, imgs: images.replacingOccurrences(of: imageFile, with: name))
}
reject("truncated XML", imgs: String(images.dropLast(18)))

let args = Array(CommandLine.arguments.dropFirst())
if !args.isEmpty {
    guard args.count == 2 else { fatalError("Usage: ./tests/manifest/run.sh [repository.xml images.xml]") }
    let live = try SDKManifest.parse(repository: Data(contentsOf: URL(fileURLWithPath: args[0])),
                                     images: Data(contentsOf: URL(fileURLWithPath: args[1])))
    expect(live.map(\.part) == SDKPart.allCases, "local copy of official indexes")
    for p in live {
        print(p.part.rawValue, p.version, p.url.lastPathComponent, p.size, p.licenseID, p.licenseText.utf8.count)
    }
}
