#!/usr/bin/env node
/**
 * HyperNexus Build & Release Script
 * Builds binaries, installers, and publishes VS Code extension
 */

const { execSync } = require('child_process');
const fs = require('fs');
const path = require('path');

const VERSION = '1.0.1';
const PLATFORMS = ['windows-amd64', 'darwin-amd64', 'darwin-arm64', 'linux-amd64', 'linux-arm64'];

// ============================================================
// UTILITY FUNCTIONS
// ============================================================

function run(cmd, opts = {}) {
    console.log(`\n$ ${cmd}`);
    try {
        return execSync(cmd, { stdio: 'inherit', ...opts });
    } catch (e) {
        console.error(`Failed: ${cmd}`);
        if (!opts.continueOnError) process.exit(1);
    }
}

function runSilent(cmd) {
    try {
        return execSync(cmd, { encoding: 'utf-8' }).trim();
    } catch {
        return null;
    }
}

function copyFile(src, dest) {
    fs.copyFileSync(src, dest);
    console.log(`  Copied: ${src} -> ${dest}`);
}

// ============================================================
// STEP 1: CLEAN
// ============================================================

function clean() {
    console.log('\n=== STEP 1: Clean ===');
    run('rm -rf dist/releases/*');
    run('rm -rf extensions/vscode-hypernexus/out/*');
    run('rm -rf extensions/vscode-hypernexus/*.vsix');
    run('rm -rf extensions/vscode-tormentnexus/out/*');
    run('rm -rf extensions/vscode-tormentnexus/*.vsix');
}

// ============================================================
// STEP 2: BUILD GO BINARIES
// ============================================================

function buildBinaries() {
    console.log('\n=== STEP 2: Build Go Binaries ===');

    for (const platform of PLATFORMS) {
        const [os, arch] = platform.split('-');
        const ext = os === 'windows' ? '.exe' : '';
        const output = `dist/releases/${platform}/hypernexus${ext}`;

        console.log(`\nBuilding ${platform}...`);
        run(`GOOS=${os} GOARCH=${arch} go build -ldflags="-s -w -X main.version=${VERSION}" -o ${output} ./cmd/hypernexus`);
    }
}

// ============================================================
// STEP 3: BUILD VS CODE EXTENSIONS
// ============================================================

function buildExtensions() {
    console.log('\n=== STEP 3: Build VS Code Extensions ===');

    // Build HyperNexus extension
    console.log('\nBuilding HyperNexus extension...');
    run('cd extensions/vscode-hypernexus && npm install && npm run compile');

    // Copy TormentNexus extension (same code, different branding)
    console.log('\nBuilding TormentNexus extension...');
    if (!fs.existsSync('extensions/vscode-tormentnexus')) {
        run('cp -r extensions/vscode-hypernexus extensions/vscode-tormentnexus');
    }

    // Update TormentNexus package.json
    const tnPkg = JSON.parse(fs.readFileSync('extensions/vscode-tormentnexus/package.json', 'utf-8'));
    tnPkg.name = 'tormentnexus';
    tnPkg.displayName = 'TormentNexus - Universal AI Control Plane';
    tnPkg.publisher = 'tormentnexus';
    fs.writeFileSync('extensions/vscode-tormentnexus/package.json', JSON.stringify(tnPkg, null, 2));

    run('cd extensions/vscode-tormentnexus && npm install && npm run compile');
}

// ============================================================
// STEP 4: PACKAGE VS CODE EXTENSIONS
// ============================================================

function packageExtensions() {
    console.log('\n=== STEP 4: Package VS Code Extensions ===');

    // Package HyperNexus
    console.log('\nPackaging HyperNexus extension...');
    run('cd extensions/vscode-hypernexus && npx vsce package --allow-missing-releases');
    const hnVsix = runSilent('ls extensions/vscode-hypernexus/*.vsix');
    if (hnVsix) {
        copyFile(hnVsix, `dist/releases/hypernexus-${VERSION}.vsix`);
    }

    // Package TormentNexus
    console.log('\nPackaging TormentNexus extension...');
    run('cd extensions/vscode-tormentnexus && npx vsce package --allow-missing-releases');
    const tnVsix = runSilent('ls extensions/vscode-tormentnexus/*.vsix');
    if (tnVsix) {
        copyFile(tnVsix, `dist/releases/tormentnexus-${VERSION}.vsix`);
    }
}

// ============================================================
// STEP 5: BUILD INSTALLERS
// ============================================================

function buildInstallers() {
    console.log('\n=== STEP 5: Build Installers ===');

    // Windows NSIS installer
    console.log('\nBuilding Windows installer...');
    if (fs.existsSync('installer/hypernexus.nsi')) {
        run('makensis installer/hypernexus.nsi');
    }

    // macOS DMG (requires macOS)
    if (process.platform === 'darwin') {
        console.log('\nBuilding macOS DMG...');
        run(`create-dmg --volname "HyperNexus ${VERSION}" --window-pos 200 120 --window-size 800 400 --icon-size 100 --icon "HyperNexus.app" 200 190 --hide-extension "HyperNexus.app" --app-drop-link 600 190 dist/releases/HyperNexus-${VERSION}.dmg dist/releases/darwin-amd64/ || true`);
    }

    // Linux AppImage
    console.log('\nBuilding Linux AppImage...');
    run('npx electron-builder --linux AppImage --config electron-builder.json || true', { continueOnError: true });
}

// ============================================================
// STEP 6: PUBLISH VS CODE EXTENSIONS
// ============================================================

function publishExtensions() {
    console.log('\n=== STEP 6: Publish VS Code Extensions ===');

    const vsceToken = process.env.VSCE_TOKEN;
    const ovsxToken = process.env.OVSX_TOKEN;

    if (!vsceToken) {
        console.log('  SKIP: VSCE_TOKEN not set');
        return;
    }

    // Publish HyperNexus
    console.log('\nPublishing HyperNexus extension...');
    run(`cd extensions/vscode-hypernexus && npx vsce publish --pat ${vsceToken}`, { continueOnError: true });

    // Publish TormentNexus
    console.log('\nPublishing TormentNexus extension...');
    run(`cd extensions/vscode-tormentnexus && npx vsce publish --pat ${vsceToken}`, { continueOnError: true });

    // Publish to Open VSX (optional)
    if (ovsxToken) {
        console.log('\nPublishing to Open VSX...');
        run(`cd extensions/vscode-hypernexus && npx ovsx publish --pat ${ovsxToken}`, { continueOnError: true });
        run(`cd extensions/vscode-tormentnexus && npx ovsx publish --pat ${ovsxToken}`, { continueOnError: true });
    }
}

// ============================================================
// STEP 7: CREATE RELEASE ARCHIVES
// ============================================================

function createArchives() {
    console.log('\n=== STEP 7: Create Release Archives ===');

    for (const platform of PLATFORMS) {
        const [os] = platform.split('-');
        const ext = os === 'windows' ? '.exe' : '';

        if (os === 'windows') {
            run(`cd dist/releases/${platform} && zip ../hypernexus-${platform}.zip hypernexus.exe`);
        } else {
            run(`cd dist/releases/${platform} && tar czf ../hypernexus-${platform}.tar.gz hypernexus`);
        }
    }
}

// ============================================================
// STEP 8: GENERATE CHECKSUMS
// ============================================================

function generateChecksums() {
    console.log('\n=== STEP 8: Generate Checksums ===');

    const releases = fs.readdirSync('dist/releases').filter(f =>
        f.endsWith('.zip') || f.endsWith('.tar.gz') || f.endsWith('.vsix') || f.endsWith('.exe')
    );

    let checksums = '';
    for (const file of releases) {
        const hash = runSilent(`sha256sum dist/releases/${file}`);
        if (hash) {
            checksums += hash + '\n';
        }
    }

    fs.writeFileSync('dist/releases/checksums.txt', checksums);
    console.log('  Generated checksums.txt');
}

// ============================================================
// STEP 9: UPDATE VERSION
// ============================================================

function updateVersion() {
    console.log('\n=== STEP 9: Update Version ===');

    // Update VERSION file
    fs.writeFileSync('VERSION', VERSION);
    console.log(`  Updated VERSION to ${VERSION}`);

    // Update CHANGELOG.md
    const changelog = fs.readFileSync('CHANGELOG.md', 'utf-8');
    const date = new Date().toISOString().split('T')[0];
    const newEntry = `## [${VERSION}] - ${date}\n\n### Added\n- Universal AI client installer\n- VS Code extension for HyperNexus and TormentNexus\n- Auto-detection of 30+ AI clients\n- MCP config injection for all IDEs\n\n`;

    if (!changelog.includes(`[${VERSION}]`)) {
        fs.writeFileSync('CHANGELOG.md', newEntry + changelog);
        console.log('  Updated CHANGELOG.md');
    }
}

// ============================================================
// STEP 10: GIT OPERATIONS
// ============================================================

function gitOperations() {
    console.log('\n=== STEP 10: Git Operations ===');

    run('git add -A');
    run(`git commit -m "release: v${VERSION}

- Built binaries for ${PLATFORMS.length} platforms
- Published VS Code extensions (HyperNexus + TormentNexus)
- Created installers for Windows, macOS, Linux
- Generated checksums"`, { continueOnError: true });

    run(`git tag -a v${VERSION} -m "Release v${VERSION}"`, { continueOnError: true });
    run('git push origin main --tags', { continueOnError: true });
}

// ============================================================
// MAIN
// ============================================================

async function main() {
    console.log(`\n========================================`);
    console.log(`  HyperNexus Build & Release v${VERSION}`);
    console.log(`========================================\n`);

    const step = process.argv[2] || 'all';

    switch (step) {
        case 'clean': clean(); break;
        case 'binaries': buildBinaries(); break;
        case 'extensions': buildExtensions(); break;
        case 'package': packageExtensions(); break;
        case 'installers': buildInstallers(); break;
        case 'publish': publishExtensions(); break;
        case 'archives': createArchives(); break;
        case 'checksums': generateChecksums(); break;
        case 'version': updateVersion(); break;
        case 'git': gitOperations(); break;
        case 'all':
            clean();
            buildBinaries();
            buildExtensions();
            packageExtensions();
            buildInstallers();
            createArchives();
            generateChecksums();
            updateVersion();
            publishExtensions();
            gitOperations();
            break;
        default:
            console.log('Usage: node build.mjs [step]');
            console.log('Steps: clean, binaries, extensions, package, installers, publish, archives, checksums, version, git, all');
    }

    console.log('\n========================================');
    console.log('  Build Complete!');
    console.log('========================================\n');
}

main().catch(console.error);
