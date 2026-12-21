class Avdslim < Formula
  desc "Cut Android emulator (AVD) host RAM from ~8.5 GB to ~2.5 GB on Apple Silicon & Linux"
  homepage "https://github.com/kdbhalala/avdslim"
  version "1.0.19"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/kdbhalala/avdslim/releases/download/v1.0.19/avdslim_v1.0.19_darwin_arm64.tar.gz"
      sha256 "4a8c4a0aafd1c137f8204b3dec0a746321ff19af494d6a92c019bec6fe46298c"
    else
      url "https://github.com/kdbhalala/avdslim/releases/download/v1.0.19/avdslim_v1.0.19_darwin_amd64.tar.gz"
      sha256 "09a259c0c1025f752117c5cd664d61b5d7889fc72de1384dd8d1a4bf33cb769b"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "https://github.com/kdbhalala/avdslim/releases/download/v1.0.19/avdslim_v1.0.19_linux_arm64.tar.gz"
      sha256 "abcd379133c491f1bef44e277cfe14da21f89b18357888646fccb43be8e48a3a"
    else
      url "https://github.com/kdbhalala/avdslim/releases/download/v1.0.19/avdslim_v1.0.19_linux_amd64.tar.gz"
      sha256 "ef10fcf1bb936788bfa6cc09b965352aeff69f9c507d6c6b40c3ac1e57fd92cf"
    end
  end

  def install
    bin.install "avdslim"
  end

  test do
    assert_match "avdslim", shell_output("#{bin}/avdslim version")
  end
end
