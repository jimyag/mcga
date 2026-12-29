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
  gst_all_1,
  imagemagick,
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
  vendorHash = "sha256-krg+Nx45VSXS/d+mDm0JbEfNlXEo53/p0ulp23D9CcI=";

  env.CGO_ENABLED = 0;
  tags = [ "mygo_nowebview" ];
  ldflags = [
    "-s"
    "-w"
    "-X main.version=0.2.0-dev"
    "-X github.com/jimyag/mcga/internal/history.magick=${lib.getExe imagemagick}"
    "-X github.com/jimyag/mcga/internal/app.gstPlugins=${
      lib.makeSearchPath "lib/gstreamer-1.0" (
        with gst_all_1;
        [
          gstreamer
          gst-plugins-base
          gst-plugins-good
          gst-plugins-bad
          gst-libav
        ]
      )
    }"
    # The app loads GTK as it runs. A wrapper would rename the process.
    "-r ${
      lib.makeLibraryPath [
        cairo
        gdk-pixbuf
        glib
        graphene
        gtk4
        gtk4-layer-shell
        gst_all_1.gstreamer
        gst_all_1.gst-plugins-base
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
