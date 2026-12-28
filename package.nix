{
  lib,
  buildGoModule,
  go_1_27,
  copyDesktopItems,
  makeDesktopItem,
  cairo,
  gdk-pixbuf,
  glib,
  graphene,
  gtk4,
  gtk4-layer-shell,
  libglvnd,
  pango,
  vulkan-loader,
  wayland,
}:

(buildGoModule.override { go = go_1_27; }) {
  pname = "mcga";
  version = "0.2.0-dev";

  src = lib.fileset.toSource {
    root = ./.;
    fileset = lib.fileset.unions [
      ./go.mod
      ./go.sum
      ./main.go
      ./internal
      ./resources/icon.png
    ];
  };
  vendorHash = "sha256-Hrpt2Qi+CqfKpsuOSAy5krWKPMZXbls4+86Ws9Btmls=";

  env.CGO_ENABLED = 0;
  tags = [ "mygo_nowebview" ];
  ldflags = [
    "-s"
    "-w"
    "-X main.version=0.2.0-dev"
    # The app loads GTK as it runs. A wrapper would rename the process.
    "-r ${
      lib.makeLibraryPath [
        cairo
        gdk-pixbuf
        glib
        graphene
        gtk4
        gtk4-layer-shell
        libglvnd
        pango
        vulkan-loader
        wayland
      ]
    }"
  ];
  # It would drop that path, as nothing links to the libraries, and break Go's own layout.
  dontPatchELF = true;
  subPackages = [ "." ];

  nativeBuildInputs = [ copyDesktopItems ];

  desktopItems = [
    # The desktop knows the app by the name of its executable, which it asks
    # for before it binds the global shortcut.
    (makeDesktopItem {
      name = "mcga";
      desktopName = "MCGA";
      comment = "Parse what you copy and search what you copied";
      exec = "mcga";
      icon = "mcga";
      categories = [ "Utility" ];
      startupWMClass = "mcga";
    })
  ];

  postInstall = ''
    install -Dm644 resources/icon.png $out/share/icons/hicolor/512x512/apps/mcga.png
  '';

  meta = {
    description = "Clipboard history that parses what you copy";
    homepage = "https://github.com/jimyag/mcga";
    platforms = lib.platforms.linux;
    mainProgram = "mcga";
  };
}
