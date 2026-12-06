/*
 * EZGG Live brand: puts the EZ icon and the EZGG Live name on the running app.
 *
 *   - window icon (title bar top-left, taskbar, Alt+Tab) on every window,
 *     including dialogs, projectors and the stats window
 *   - system tray icon, with live / paused variants that follow OBS's own states
 *   - main window title: "OBS 33.0.3 - Portable Mode - Profile: X - Scenes: Y"
 *     becomes "EZGG Live - Profile: X - Scenes: Y"
 *
 * The .exe's own icon and its Task Manager name are set at build time
 * (scripts/brand.ps1), because those live in the exe's resources.
 *
 * Copyright (C) 2026 EZGGco
 *
 * This program is free software; you can redistribute it and/or modify it under
 * the terms of the GNU General Public License as published by the Free Software
 * Foundation; either version 2 of the License, or (at your option) any later
 * version. See https://www.gnu.org/licenses/old-licenses/gpl-2.0.html
 */

#include <obs-module.h>
#include <obs-frontend-api.h>

#include <QApplication>
#include <QEvent>
#include <QIcon>
#include <QMainWindow>
#include <QPointer>
#include <QRegularExpression>
#include <QSystemTrayIcon>
#include <QTimer>
#include <QWidget>

OBS_DECLARE_MODULE()
OBS_MODULE_AUTHOR("EZGGco")

static const char *const kAppName = "EZGG Live";

MODULE_EXPORT const char *obs_module_name(void)
{
	return "EZGG Live brand";
}

MODULE_EXPORT const char *obs_module_description(void)
{
	return "EZ icon and EZGG Live name on the app window and tray.";
}

namespace {

enum class TrayState { Idle, Active, Paused };

struct Icons {
	QIcon app;
	QIcon trayIdle;
	QIcon trayActive;
	QIcon trayPaused;
};

Icons icons;
QPointer<QWidget> mainWindow;
QPointer<QTimer> trayTimer;
QObject *filter = nullptr;

QIcon LoadIcon(const char *prefix)
{
	static const int sizes[] = {16, 20, 24, 32, 40, 48, 64, 128, 256};
	QIcon icon;
	for (int s : sizes) {
		QString rel = QString("icons/%1-%2.png").arg(prefix).arg(s);
		char *path = obs_module_file(rel.toUtf8().constData());
		if (path) {
			icon.addFile(QString::fromUtf8(path), QSize(s, s));
			bfree(path);
		}
	}
	return icon;
}

bool Same(const QIcon &a, const QIcon &b)
{
	return a.cacheKey() == b.cacheKey();
}

void BrandWindow(QWidget *w)
{
	if (!icons.app.isNull() && !Same(w->windowIcon(), icons.app))
		w->setWindowIcon(icons.app);
}

/* "OBS [Studio ]<version>[ (Safe Mode)][ - Portable Mode] - Profile: X - Scenes: Y"
 * -> "EZGG Live[ (Safe Mode)] - Profile: X - Scenes: Y"
 * "Portable Mode" is localized, so it's recognised as the first " - " part without a ':'
 * (the profile and scene parts are always "Label: name"). */
QString BrandTitle(const QString &title)
{
	static const QRegularExpression prefix("^OBS (Studio )?\\S+");
	QRegularExpressionMatch m = prefix.match(title);
	if (!m.hasMatch())
		return title;

	QString rest = title.mid(m.capturedLength());
	int start = rest.indexOf(" - ");
	if (start >= 0) {
		int end = rest.indexOf(" - ", start + 3);
		QString part = rest.mid(start + 3, end < 0 ? -1 : end - start - 3);
		if (end >= 0 && !part.contains(':'))
			rest.remove(start, end - start);
	}
	return QString::fromUtf8(kAppName) + rest;
}

void BrandMainTitle()
{
	if (!mainWindow)
		return;
	QString title = mainWindow->windowTitle();
	QString branded = BrandTitle(title);
	if (branded != title)
		mainWindow->setWindowTitle(branded);
}

TrayState CurrentTrayState()
{
	if (obs_frontend_recording_paused())
		return TrayState::Paused;
	if (obs_frontend_streaming_active() || obs_frontend_recording_active() ||
	    obs_frontend_replay_buffer_active() || obs_frontend_virtualcam_active())
		return TrayState::Active;
	return TrayState::Idle;
}

/* OBS swaps its tray icon on start/stop/pause, and creates a new tray icon when
 * the tray is turned on in Settings, so this runs after every frontend event and
 * on a slow timer. It only touches the icon when it isn't already ours. */
void BrandTray()
{
	auto *tray = static_cast<QSystemTrayIcon *>(obs_frontend_get_system_tray());
	if (!tray)
		return;

	const QIcon *want = &icons.trayIdle;
	switch (CurrentTrayState()) {
	case TrayState::Active:
		want = &icons.trayActive;
		break;
	case TrayState::Paused:
		want = &icons.trayPaused;
		break;
	case TrayState::Idle:
		break;
	}
	if (!want->isNull() && !Same(tray->icon(), *want))
		tray->setIcon(*want);
	if (tray->toolTip() != QString::fromUtf8(kAppName))
		tray->setToolTip(QString::fromUtf8(kAppName));
}

void BrandAll()
{
	if (qApp && !icons.app.isNull())
		qApp->setWindowIcon(icons.app);
	for (QWidget *w : QApplication::topLevelWidgets())
		BrandWindow(w);
	BrandMainTitle();
	BrandTray();
}

/* App-wide filter: brands each window as it's shown (Settings, projectors,
 * Stats... set OBS's icon in their constructors) and keeps the main title
 * branded every time OBS rewrites it (profile / scene collection changes). */
class BrandFilter : public QObject {
public:
	using QObject::QObject;

protected:
	bool eventFilter(QObject *obj, QEvent *event) override
	{
		switch (event->type()) {
		case QEvent::Show:
		case QEvent::WindowIconChange:
			if (obj->isWidgetType()) {
				auto *w = static_cast<QWidget *>(obj);
				if (w->isWindow())
					BrandWindow(w);
			}
			break;
		case QEvent::WindowTitleChange:
			if (obj == mainWindow)
				BrandMainTitle();
			break;
		default:
			break;
		}
		return false;
	}
};

void Shutdown()
{
	if (trayTimer) {
		trayTimer->stop();
		delete trayTimer;
	}
	if (filter) {
		if (qApp)
			qApp->removeEventFilter(filter);
		delete filter;
		filter = nullptr;
	}
}

void OnFrontendEvent(enum obs_frontend_event event, void *)
{
	if (event == OBS_FRONTEND_EVENT_EXIT) {
		Shutdown();
		return;
	}
	/* Queued, so it runs after OBS has finished handling the event
	 * (and set its own tray icon). */
	QTimer::singleShot(0, qApp, [] {
		BrandMainTitle();
		BrandTray();
	});
}

} // namespace

bool obs_module_load(void)
{
	icons.app = LoadIcon("app");
	icons.trayIdle = LoadIcon("tray");
	icons.trayActive = LoadIcon("tray-live");
	icons.trayPaused = LoadIcon("tray-paused");
	if (icons.app.isNull()) {
		blog(LOG_WARNING, "[ezgg-live-brand] icons not found in the plugin's data folder");
		return true;
	}

	mainWindow = static_cast<QMainWindow *>(obs_frontend_get_main_window());

	filter = new BrandFilter();
	qApp->installEventFilter(filter);

	trayTimer = new QTimer();
	trayTimer->setInterval(1000);
	QObject::connect(trayTimer, &QTimer::timeout, [] { BrandTray(); });
	trayTimer->start();

	obs_frontend_add_event_callback(OnFrontendEvent, nullptr);
	BrandAll();

	blog(LOG_INFO, "[ezgg-live-brand] loaded");
	return true;
}

void obs_module_post_load(void)
{
	BrandAll();
}

void obs_module_unload(void)
{
	obs_frontend_remove_event_callback(OnFrontendEvent, nullptr);
	Shutdown();
}
