class Avdslim < Formula
  desc "Cut Android emulator (AVD) host RAM from ~8.5 GB to ~2.5 GB on Apple Silicon & Linux"
  homepage "https://github.com/kdbhalala/avdslim"
  version "1.0.18"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/kdbhalala/avdslim/releases/download/v1.0.18/avdslim_v1.0.18_darwin_arm64.tar.gz"
      sha256 "1ee2eb7a44077e8887045cc6ccfe7037087bed5cabef9d19b9983a23d7d90fdd"
    else
      url "https://github.com/kdbhalala/avdslim/releases/download/v1.0.18/avdslim_v1.0.18_darwin_amd64.tar.gz"
      sha256 "6d21af1b183ae34a50e814dc23a9b423a298048c0bc4d2d0175c8edfd6ba82c6"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "https://github.com/kdbhalala/avdslim/releases/download/v1.0.18/avdslim_v1.0.18_linux_arm64.tar.gz"
      sha256 "d1532ed44ecf362678869c39d25f62ab4ba00f600e2d03a3e3d3e57b333385bf"
    else
      url "https://github.com/kdbhalala/avdslim/releases/download/v1.0.18/avdslim_v1.0.18_linux_amd64.tar.gz"
      sha256 "662e6ccf9917ae5828d35973d42cb9b2d9b8a1117a60715d07ce562a2a35a634"
    end
  end

  def install
    bin.install "avdslim"
  end

  test do
    assert_match "avdslim", shell_output("#{bin}/avdslim version")
  end
end
