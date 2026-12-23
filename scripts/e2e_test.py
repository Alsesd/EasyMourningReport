# /// script
# requires-python = ">=3.10"
# dependencies = ["playwright"]
# ///
"""Browser smoke test: drives the real app (store clerk on mobile, admin on desktop).

Usage:  go build -o dist/legkyi ./cmd/server   (after `npm run build` in frontend/)
        CHROMIUM_PATH=/opt/pw-browsers/chromium uv run scripts/e2e_test.py
LEGKYI_E2E_BINARY overrides the binary path (default dist/legkyi).
"""
import os
import time
import shutil
import subprocess
import tempfile
from pathlib import Path
from zipfile import ZipFile
from playwright.sync_api import sync_playwright

BUSINESS_TIMEZONE = "Europe/Kyiv"

def dismiss_first_login_dialogs(pg):
    """The first password sign-in on a device offers biometric sign-in ("Не зараз"). It is the only dialog over the
    landing page: the device setup (notifications / install) must wait for the person's second page."""
    pg.wait_for_selector('[role="dialog"]', state="visible", timeout=5000)
    dialog = pg.get_by_role("dialog")
    btn = dialog.get_by_role("button", name="Не зараз")
    assert btn.count(), "an unexpected dialog is open over the landing page"
    btn.first.click()
    pg.wait_for_selector('[role="dialog"]', state="detached", timeout=5000)
    pg.wait_for_timeout(1500)
    assert pg.get_by_role("dialog").count() == 0, "the device setup must not open over the landing page"


def new_context(browser, *, fresh_device=False, **options):
    """Keep browser dates aligned with the app's business calendar, not the runner's timezone."""
    context = browser.new_context(timezone_id=BUSINESS_TIMEZONE, **options)
    if fresh_device:
        # A fresh device has not answered the prompt; headless Chromium may deny it by default.
        context.add_init_script("""
            if (typeof Notification !== "undefined") {
                Object.defineProperty(Notification, "permission", { get: () => "default" });
            }
        """)
    return context


def dismiss_device_setup(pg):
    """After the person's second page the device setup (notifications / install) is offered once: «Пізніше»."""
    pg.wait_for_selector('[role="dialog"]', state="visible", timeout=5000)
    pg.get_by_role("dialog").get_by_role("button", name="Пізніше").click()
    pg.wait_for_selector('[role="dialog"]', state="detached", timeout=5000)


def check_switch(scope, name):
    """Turn on a ui/Switch (a visually hidden checkbox inside its label) by clicking the label."""
    switch = scope.get_by_role("switch", name=name, exact=True)
    if not switch.is_checked():
        scope.locator(f'label:has(input[role="switch"][aria-label="{name}"])').click()
    assert switch.is_checked(), f"switch «{name}» did not turn on"


def desk_product_request(pg, query, product, deceased, quantity):
    """A desk orders a product on the «Продукція» tab, leaving the car to the dispatcher."""
    pg.goto("http://127.0.0.1:8888/admin/transport?tab=products")
    pg.click('button:has-text("Нова заявка")')
    dialog = pg.get_by_role("dialog")
    box = dialog.get_by_role("combobox", name="Товар")
    box.fill(query)
    dialog.locator('[role="listbox"]:visible [role="option"]', has_text=product).click()
    for _ in range(quantity - 1):
        dialog.get_by_role("button", name=f"Збільшити кількість: {product}").click()
    dialog.locator("#request-deceased").fill(deceased)
    assert dialog.get_by_role("combobox", name="Бажане авто").input_value() == ""
    dialog.get_by_role("button", name="Надіслати").click()
    pg.wait_for_selector("text=Заявку надіслано", timeout=5000)
    pg.wait_for_selector(f'article:has-text("{deceased}") >> text=Надіслано', timeout=5000)


def run_tests():
    test_dir = tempfile.mkdtemp(prefix="legkyi_test_")
    print(f"Using isolated test directory: {test_dir}")

    env = os.environ.copy()
    env["LEGKYI_DATA_DIR"] = test_dir
    env["ADMIN_PASSWORD"] = "Admin123pass"
    env["APP_TIMEZONE"] = BUSINESS_TIMEZONE
    env["DEMO"] = "1"
    env["AUTO_UPDATE"] = "0"  # a stamped CI build must never update itself during a test
    env["COOKIE_SECURE"] = "0"
    env["HOST"] = "127.0.0.1"
    env["PORT"] = "8888"
    env["TUNNEL_ENABLED"] = "0"  # The app's optional .env loader must not enable a real tunnel in tests.

    # The binary runs in the throwaway folder so a repository .env cannot point its data or backups
    # at the real ones.
    root = Path(__file__).resolve().parents[1]
    go_binary = os.getenv("LEGKYI_E2E_BINARY") or str(root / "dist" / "legkyi")
    env["LEGKYI_BACKUPS_DIR"] = os.path.join(test_dir, "backups")
    command, workdir = [os.path.abspath(go_binary)], test_dir
    server_process = subprocess.Popen(
        command,
        cwd=workdir,
        env=env,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
    )

    time.sleep(2)
    console_errors = []
    expected_conflicts = [0]  # refusals a step provokes on purpose (the browser logs each failed request)

    try:
        with sync_playwright() as p:
            # CHROMIUM_PATH lets the script reuse an already-installed browser instead of `playwright install`.
            browser = p.chromium.launch(headless=True, executable_path=os.getenv("CHROMIUM_PATH") or None)

            # -------------------------------------------------------------
            # 1. Store Clerk Flow (Mobile viewport 390x844)
            # -------------------------------------------------------------
            print("\n--- 1. Testing Store Clerk Flow at 390x844 ---")
            context = new_context(browser, fresh_device=True, viewport={"width": 390, "height": 844})
            page = context.new_page()

            def on_console(msg):
                if msg.type == "error":
                    # Filter out expected 401 when first visiting /login unauthenticated or logging out
                    if "401" in msg.text:
                        return
                    if "409" in msg.text and expected_conflicts[0] > 0:
                        expected_conflicts[0] -= 1
                        return
                    console_errors.append(f"[{msg.type}] {msg.text}")
                    print(f"Browser console [{msg.type}]: {msg.text}")

            page.on("console", on_console)
            page.on("pageerror", lambda err: console_errors.append(f"[pageerror] {err}"))

            def on_response(resp):
                # Refused API calls are printed with their body: the first thing to read when a step times out.
                if "/api/" in resp.url and resp.status >= 400 and not (resp.status == 401 and resp.url.endswith("/session")):
                    try:
                        body = resp.text()[:300]
                    except Exception:
                        body = ""
                    print(f"  [api {resp.status}] {resp.request.method} {resp.url} {body}")

            page.on("response", on_response)

            page.goto("http://127.0.0.1:8888/login")
            page.wait_for_load_state("networkidle")
            print("Login page title:", page.title())

            # Fill login form
            page.fill('#login-username', "store1")
            page.fill('#login-password', "Store1-demo")
            page.click('button[type="submit"]')

            # Wait for navigation to /report
            page.wait_for_url("**/report", timeout=5000)
            print("Successfully navigated to:", page.url)

            # The first password sign-in on a device offers biometric sign-in; decline it
            dismiss_first_login_dialogs(page)
            print("Biometric offer shown and declined")

            # The report opens on today's day: a strip of the month's days, today's chip pressed
            page.wait_for_selector('text=Яблука, кг', timeout=5000)
            today_chip = page.locator('[role="group"][aria-label="Дні місяця"] button[aria-pressed="true"]')
            assert "сьогодні" in (today_chip.get_attribute("aria-label") or ""), "the report must open on today"
            page.set_viewport_size({"width": 320, "height": 700})
            page.wait_for_function("""() => {
                const day = document.querySelector('[aria-label="Дні місяця"] button[aria-pressed="true"]');
                const box = day.getBoundingClientRect(), strip = day.parentElement.getBoundingClientRect();
                return box.left >= strip.left - 1 && box.right <= strip.right + 1;
            }""")
            page.set_viewport_size({"width": 390, "height": 844})
            print("Store report loaded on today's day with products!")

            # Verify store name
            # The report renders inside the shell: the phone bottom navigation reaches the other sections
            assert "Підрозділ 1" in page.inner_text("main"), "the page names the store"
            bottom_nav = page.locator('nav[aria-label="Внутрішній портал"]:visible')
            assert bottom_nav.get_by_role("link", name="Транспорт").count() == 1, "the store page must link to the other sections"
            print("Store page is inside the shell with navigation to the other sections!")

            # Test quantity stepper (+ button)
            plus_buttons = page.locator('button[aria-label^="Збільшити кількість"]').all()
            print(f"Found {len(plus_buttons)} increment buttons")
            assert len(plus_buttons) >= 3
            plus_buttons[0].click()
            time.sleep(0.5)

            # Check unsaved changes badge
            assert page.locator('text=Є незбережені зміни').count() > 0
            print("Unsaved changes indicator appeared!")

            # Save draft
            save_draft_btn = page.locator('footer button:has-text("Зберегти чернетку")')
            print("Clicking save draft...")
            save_draft_btn.click()
            page.wait_for_selector('text=Чернетку дня збережено', timeout=5000)
            print("Draft saved confirmed!")

            # Submit the day
            submit_btn = page.locator('footer button:has-text("Надіслати день")')
            print("Clicking submit report...")
            submit_btn.click()

            # Confirm dialog
            page.wait_for_selector('[role="dialog"]', timeout=3000)
            confirm_btn = page.locator('[role="dialog"] button:has-text("Так, надіслати")')
            confirm_btn.click()

            page.wait_for_selector('text=Звіт за день надіслано й заблоковано', timeout=5000)
            print("Submit confirmed and locked!")
            assert "Надіслав(ла): store1" in page.inner_text("main"), "the page must name the employee who submitted"
            print("Report is signed by the submitting employee!")

            # Verify inputs are now disabled
            first_input = page.locator('input[inputmode="numeric"]').first
            assert first_input.is_disabled(), "Quantity input should be disabled after submission"
            print("Verified report is read-only after submission.")

            # The month as a whole is a reviewer's view: the store has no «Місяць» in the strip
            assert page.locator('[role="group"][aria-label="Дні місяця"] button', has_text="Місяць").count() == 0
            print("Store sees days only!")

            # Transport desk: the same user places an order for today
            page.locator('nav[aria-label="Внутрішній портал"]:visible').get_by_role("link", name="Транспорт").click()
            page.wait_for_url("**/admin/transport", timeout=5000)
            dismiss_device_setup(page)
            page.click('button:has-text("Нове замовлення")')
            page.fill('#order-deceased', "Тестовий Т. Т.")
            # The car is a required pick from the fleet. DEMO seeds four cars and books АА 1234 ВВ for the demo
            # orders at 09:30, so the desk searches for a free one by a part of its plate (Latin letters work too).
            page.fill('#order-car', "ka 0101")
            page.locator('[role="listbox"]:visible [role="option"]', has_text="КА 0101 КК").click()
            page.fill('#delivery-departure', "вул. Квітуча, 5")
            page.fill('#delivery-time', "0930")
            page.fill('#delivery-destination', "Морг №1")
            page.click('[role="dialog"] button:has-text("Надіслати")')
            page.wait_for_selector('text=Замовлення надіслано', timeout=5000)
            page.wait_for_selector('article:has-text("Тестовий Т. Т.")', timeout=5000)
            assert page.locator('article:has-text("Тестовий Т. Т.") >> text=Надіслано').count() > 0
            print("Desk placed a transport order!")
            # The saved order's dialog closes with an animation; on a phone a tap during it counts as a tap outside
            # that closing dialog and would shut the next one at once, so wait until it is gone.
            page.get_by_role("dialog").wait_for(state="detached", timeout=5000)

            # Transport v3: an order with a farewell ritual in a mourning house and a cemetery as the last point.
            # One car does both parts: it is booked as one block from pickup until the cemetery (14:00–18:00);
            # the carrying has no time of its own, it starts when the ritual ends.
            page.click('button:has-text("Нове замовлення")')
            dialog = page.get_by_role("dialog")
            dialog.locator('#order-deceased').fill("Ритуальна Р. Р.")
            dialog.locator('#order-car').fill("вс 5678")
            dialog.locator('[role="listbox"]:visible [role="option"]', has_text="ВС 5678 АА").click()
            dialog.locator('#delivery-time').fill("1400")
            dialog.locator('#delivery-departure').fill("вул. Садова, 3")
            check_switch(dialog, "Прощання")
            dialog.locator('#ritual-place').select_option(label="Зал прощання на Лук’янівці")
            assert dialog.locator('#delivery-destination').input_value() == "Зал прощання на Лук’янівці", "the ritual place fills an empty destination"
            dialog.locator('#ritual-time').fill("1500")
            dialog.get_by_text("Триває 1 год: до 16:00").wait_for(timeout=3000)
            check_switch(dialog, "Винос")
            assert dialog.locator('#carriers-time').count() == 0, "with a ritual the carrying has no time field"
            dialog.get_by_text("Винос о 16:00 — одразу після прощання").wait_for(timeout=3000)
            dialog.get_by_role("radio", name="Кладовище").check()
            dialog.locator('#carriers-final').select_option(label="Байкове кладовище")
            dialog.get_by_text("Авто буде зайняте 14:00–18:00").wait_for(timeout=3000)
            dialog.get_by_role("button", name="Надіслати").click()
            page.wait_for_selector('text=Замовлення надіслано', timeout=5000)
            card = page.locator('article:has-text("Ритуальна Р. Р.")')
            card.get_by_text("Зал прощання на Лук’янівці · 15:00–16:00").wait_for(timeout=5000)
            card.get_by_text("Кладовище: Байкове кладовище").wait_for(timeout=5000)
            print("Desk placed an order with a ritual and a cemetery; the carrying follows the ritual!")

            # Product requests without a car: one to load onto the order above, one for a goods run
            desk_product_request(page, "ябл", "Яблука, кг", "Тестовий Т. Т.", 2)
            desk_product_request(page, "хлі", "Хліб", "Рейс А", 1)
            print("Desk sent two product requests!")

            # Logout through the account menu
            page.locator('button[aria-label^="Обліковий запис"]:visible').first.click()
            page.get_by_role("menuitem", name="Вийти").click()
            page.wait_for_url("**/login", timeout=5000)
            print("Successfully logged out!")
            context.close()

            # The second desk orders milk for the same run
            desk2 = new_context(browser, viewport={"width": 390, "height": 844}, is_mobile=True)
            page2 = desk2.new_page()
            page2.on("console", on_console)
            page2.on("pageerror", lambda err: console_errors.append(f"[pageerror] {err}"))
            page2.on("response", on_response)
            page2.goto("http://127.0.0.1:8888/login")
            page2.fill('#login-username', "store2")
            page2.fill('#login-password', "Store2-demo")
            page2.click('button[type="submit"]')
            page2.wait_for_url("**/report", timeout=5000)
            dismiss_first_login_dialogs(page2)
            desk_product_request(page2, "мол", "Молоко, 1 л", "Рейс Б", 3)
            print("Second desk sent a product request!")

            # The second desk wants the same hall while the first desk's ritual holds it: the form shows the hall
            # busy (anonymised) and the server refuses the order.
            page2.goto("http://127.0.0.1:8888/admin/transport")
            page2.click('button:has-text("Нове замовлення")')
            dialog = page2.get_by_role("dialog")
            dialog.locator('#order-deceased').fill("Зайнятий З. З.")
            dialog.locator('#order-car').fill("ка 0101")
            dialog.locator('[role="listbox"]:visible [role="option"]', has_text="КА 0101 КК").click()
            dialog.locator('#delivery-time').fill("1500")
            dialog.locator('#delivery-departure').fill("вул. Лісова, 1")
            check_switch(dialog, "Прощання")
            dialog.locator('#ritual-place').select_option(label="Зал прощання на Лук’янівці")
            dialog.locator('#ritual-time').fill("1530")
            dialog.get_by_text("Того дня зал зайнятий: 15:00–16:00").wait_for(timeout=5000)
            expected_conflicts[0] += 1
            dialog.get_by_role("button", name="Надіслати").click()
            dialog.get_by_text("Зал прощання на Лук’янівці уже зайнятий: 15:00–16:00", exact=False).wait_for(timeout=5000)
            assert page2.locator('article:has-text("Зайнятий З. З.")').count() == 0
            desk2.close()
            print("An order overlapping the booked hall is refused!")

            # -------------------------------------------------------------
            # 2. Admin Flow (Desktop viewport 1280x800)
            # -------------------------------------------------------------
            print("\n--- 2. Testing Admin Flow at 1280x800 ---")
            admin_context = new_context(browser, fresh_device=True, viewport={"width": 1280, "height": 800})
            admin_page = admin_context.new_page()
            admin_page.on("console", on_console)
            admin_page.on("pageerror", lambda err: console_errors.append(f"[pageerror] {err}"))
            admin_page.on("response", on_response)

            admin_page.goto("http://127.0.0.1:8888/login")
            admin_page.wait_for_load_state("networkidle")
            admin_page.fill('#login-username', "admin")
            admin_page.fill('#login-password', "Admin123pass")
            admin_page.click('button[type="submit"]')

            admin_page.wait_for_url("**/admin/**", timeout=5000)
            print("Admin landed on:", admin_page.url)
            dismiss_first_login_dialogs(admin_page)
            admin_page.wait_for_selector('text=Товари за день', timeout=5000)
            print("Admin review page opened on the day tab")

            # Dispatcher answers the desk's transport order
            admin_page.goto("http://127.0.0.1:8888/admin/transport")
            admin_page.wait_for_selector('article:has-text("Тестовий Т. Т.")', timeout=5000)
            admin_page.locator('article:has-text("Тестовий Т. Т.") button:has-text("Прийняти")').click()
            admin_page.fill('#status-note', "Авто виїде о 8:40")
            admin_page.click('[role="dialog"] button:has-text("Застосувати")')
            admin_page.wait_for_selector('article:has-text("Тестовий Т. Т.") >> text=Авто виїде о 8:40', timeout=5000)
            print("Dispatcher replied to the transport order!")
            admin_page.locator('article:has-text("демо 1") button:has-text("Призначити носіїв")').click()
            admin_page.fill('[role="dialog"] input[aria-label="Носій 1"]', "Петренко О.")
            admin_page.click('[role="dialog"] button:has-text("Зберегти")')
            admin_page.wait_for_selector('article:has-text("демо 1") >> text=Петренко О.', timeout=5000)
            admin_page.click('a:has-text("Схема виносу")')
            admin_page.wait_for_url("**/admin/transport/schedule**", timeout=5000)
            admin_page.wait_for_selector('tr:has-text("демо 1") >> text=Петренко О.', timeout=5000)
            print("Dispatcher assigned bearers and the schedule shows them!")

            # The time sheet: the car's one block and the hall's ritual hour, on today's column
            admin_page.goto("http://127.0.0.1:8888/admin/transport?tab=timesheet")
            sheet = admin_page.locator("#timesheet table")
            car_cell = sheet.locator('button[aria-label^="ВС 5678 АА, "][aria-label*="14:00–18:00 (Ритуальна Р. Р., Підрозділ 1)"]')
            car_cell.wait_for(timeout=5000)
            hall_cell = sheet.locator('button[aria-label^="Зал прощання на Лук’янівці, "][aria-label*="15:00–16:00 (Ритуальна Р. Р., Підрозділ 1)"]')
            hall_cell.wait_for(timeout=5000)
            hall_cell.click()
            detail = admin_page.locator("#timesheet-day")
            detail.get_by_text("Прощання", exact=True).wait_for(timeout=3000)
            detail.get_by_text("Вільно:", exact=False).wait_for(timeout=3000)
            admin_page.get_by_role("button", name="Зали й морги").click()
            assert sheet.locator('button[aria-label^="ВС 5678 АА, "]').count() == 0, "the filter hides the cars"
            print("Dispatcher sees the car block and the hall booking on the time sheet!")

            # The places list: the dispatcher adds a cemetery
            admin_page.goto("http://127.0.0.1:8888/admin/transport?tab=places")
            admin_page.locator("#place-kind").select_option("cemetery")
            admin_page.locator("#place-new-name").fill("Північне кладовище")
            admin_page.locator("#place-new-address").fill("с. Гаврилівка")
            admin_page.locator("#places-add").get_by_role("button", name="Додати місце").click()
            admin_page.wait_for_selector("text=Місце додано.", timeout=5000)
            admin_page.locator("#places-cemetery").get_by_text("Північне кладовище").wait_for(timeout=5000)
            print("Dispatcher added a place!")

            # Dispatcher loads desk 1's request onto the order that already goes there
            admin_page.goto("http://127.0.0.1:8888/admin/transport?tab=board")
            unplanned = admin_page.locator("#unplanned")
            unplanned.locator('article:has-text("Тестовий Т. Т.")').get_by_role("button", name="Додати до рейсу").click()
            dialog = admin_page.get_by_role("dialog")
            dialog.locator("label", has_text="Тестовий Т. Т.").locator('input[type="radio"]').check()
            dialog.get_by_role("textbox", name="Кількість: Яблука, кг").fill("2")
            dialog.get_by_role("button", name="Завантажити").click()
            admin_page.wait_for_selector("text=Вантаж додано", timeout=5000)
            lane = admin_page.get_by_role("region", name="КА 0101 КК")
            lane.locator('li:has-text("Тестовий Т. Т.")').get_by_role("region", name="Вантаж").get_by_text("Яблука, кг").wait_for(timeout=5000)
            print("Dispatcher loaded the request onto the desk's order; the manifest shows it!")

            # A goods run over both desks, with each stop's lines picked from that desk's requests
            admin_page.get_by_role("button", name="Новий рейс").first.click()
            dialog = admin_page.get_by_role("dialog", name="Новий рейс")
            dialog.locator("#run-car").fill("зсу")
            dialog.locator('[role="listbox"]:visible [role="option"]', has_text="ЗСУ1234").click()
            dialog.locator("#run-time").fill("1500")
            dialog.get_by_label("Зупинка 1: підрозділ").select_option(label="Підрозділ 1")
            dialog.get_by_role("combobox", name="Додати товар із заявок (1)").click()
            dialog.locator('[role="listbox"]:visible [role="option"]', has_text="Хліб").click()
            dialog.get_by_role("button", name="Додати зупинку").click()
            dialog.get_by_label("Зупинка 2: підрозділ").select_option(label="Підрозділ 2")
            dialog.get_by_role("combobox", name="Додати товар із заявок (2)").click()
            dialog.locator('[role="listbox"]:visible [role="option"]', has_text="Молоко").click()
            dialog.get_by_role("button", name="Зберегти").click()
            admin_page.wait_for_selector("text=Рейс збережено", timeout=5000)
            run_row = admin_page.get_by_role("region", name="ЗСУ1234").locator('li[aria-label^="Рейс"]')
            manifest = run_row.get_by_role("region", name="Вантаж")
            manifest.get_by_text("Хліб").wait_for(timeout=5000)
            stops = manifest.locator("ol > li").all_inner_texts()
            assert len(stops) == 2 and "Підрозділ 1" in stops[0] and "Підрозділ 2" in stops[1] and "Молоко" in stops[1], stops
            assert admin_page.locator('#unplanned article').count() == 0, "every request should be planned now"
            print("Goods run over two desks created; the manifest lists each stop in route order!")
            admin_page.goto("http://127.0.0.1:8888/admin/reports")
            admin_page.wait_for_load_state("networkidle")

            # One of the demo divisions submitted. The compact download control keeps its name on phones.
            progress = admin_page.get_by_role("progressbar", name="Надіслано 1 з 2")
            assert progress.evaluate("el => el.position") == 0.5
            admin_page.set_viewport_size({"width": 320, "height": 700})
            xlsx_link = admin_page.get_by_role("link", name="Завантажити Excel")
            assert xlsx_link.evaluate("el => el.offsetWidth >= 44 && el.offsetHeight >= 44")
            with admin_page.expect_download() as download:
                xlsx_link.click()
            with ZipFile(download.value.path()) as workbook:
                assert "xl/workbook.xml" in workbook.namelist()
            admin_page.set_viewport_size({"width": 1280, "height": 800})
            print("Submission progress and mobile Excel download verified!")

            # Navigate to Reports
            admin_page.click('a:visible:has-text("Звіти")')
            admin_page.wait_for_url("**/admin/reports**", timeout=5000)
            admin_page.wait_for_selector('text=Підрозділ 1', timeout=5000)
            print("Navigated to Reports list, store 1 card visible")

            # Check store1 report card and click into detail
            report_card = admin_page.locator('a:has-text("Підрозділ 1")').first
            report_card.click()
            admin_page.wait_for_url("**/admin/reports/**", timeout=5000)
            dismiss_device_setup(admin_page)  # the first in-app move to another page
            admin_page.wait_for_selector('text=Підрозділ 1', timeout=5000)
            print("Navigated to Report Detail:", admin_page.url)
            # The month is kept by days: open the day the store submitted
            admin_page.locator('[role="group"][aria-label="Дні місяця"] button[aria-label*="сьогодні"]').first.click()
            admin_page.wait_for_url("**day=**", timeout=5000)
            admin_page.wait_for_selector('text=Надіслав(ла): store1', timeout=5000)
            print("Admin sees who submitted the day!")

            # Unlock the day
            admin_page.locator('button:has-text("Розблокувати день")').click()
            admin_page.locator('[role="dialog"] button:has-text("Розблокувати день")').click()
            admin_page.wait_for_selector('text=День розблоковано', timeout=5000)
            print("Day unlocked successfully!")

            # The month page narrowed to one day
            admin_page.goto("http://127.0.0.1:8888/admin/reports")
            admin_page.get_by_role("combobox", name="День для перегляду").select_option(index=0)
            admin_page.wait_for_selector('text=Товари за день', timeout=5000)
            assert "day=" in (admin_page.locator('a[href*="/admin/summary.xlsx"]').get_attribute("href") or "")
            admin_page.get_by_role("tab", name="За день").press("ArrowRight")
            assert admin_page.get_by_role("tab", name="За місяць").evaluate("el => document.activeElement === el")
            admin_page.wait_for_selector('text=Товари за місяць', timeout=5000)
            assert "period=" in (admin_page.locator('a[href*="/admin/summary.xlsx"]').get_attribute("href") or "")
            admin_page.locator('a:has-text("Підрозділ 1")').first.click()
            admin_page.wait_for_selector('text=Звіт за місяць лише для перегляду', timeout=5000)
            assert admin_page.locator('button:has-text("Заблокувати звіт"), button:has-text("Розблокувати звіт")').count() == 0
            print("Day and month tabs work; the month report is read-only!")

            # Administration hub -> products (a section contributed by the reports module)
            admin_page.get_by_role("link", name="Адміністрування", exact=True).click()
            admin_page.wait_for_url("**/admin/manage", timeout=5000)
            admin_page.wait_for_selector('text=Облікові записи', timeout=5000)
            admin_page.locator('a:visible:has-text("Товари й ціни")').first.click()
            admin_page.wait_for_url("**/admin/manage/products", timeout=5000)
            admin_page.wait_for_selector('button:has-text("Створити товар")', timeout=5000)
            print("Navigated to the products section of the administration hub")

            # Order desk settings: a private provider and a division's contract numbers
            admin_page.goto("http://127.0.0.1:8888/admin/manage/order-settings")
            admin_page.get_by_role("textbox", name="Назва нової служби").fill("Служба «Спокій»")
            admin_page.get_by_role("button", name="Додати", exact=True).click()
            admin_page.get_by_role("textbox", name="Назва служби «Служба «Спокій»»").wait_for(timeout=5000)
            row = admin_page.locator("#numbering li").first
            row.get_by_label("Наступний номер").fill("118")
            row.locator('label:has(input[role="switch"])').click()
            admin_page.wait_for_selector("text=Наступний договір: № 118", timeout=5000)
            # The day strip and the calendar behind it: a typed day turns the schedule to it
            admin_page.goto("http://127.0.0.1:8888/admin/orders")
            admin_page.get_by_role("button", name="Інший день: відкрити календар").click()
            admin_page.get_by_role("grid").wait_for(timeout=5000)
            admin_page.get_by_role("textbox", name="Вписати дату").fill("1.1")
            admin_page.get_by_role("button", name="Обрати", exact=True).click()
            admin_page.get_by_role("heading", name="1 січня").wait_for(timeout=5000)
            admin_page.goto("http://127.0.0.1:8888/admin/manage/products")
            admin_page.wait_for_selector('button:has-text("Створити товар")', timeout=5000)
            print("Order settings, the day strip and the calendar work!")

            # Add a new product
            admin_page.click('button:has-text("Створити товар")')
            admin_page.wait_for_selector('input[placeholder*="Введіть назву"]', timeout=3000)
            admin_page.fill('input[placeholder*="Введіть назву"]', "Тестовий Чай")
            admin_page.fill('input[placeholder*="0.00"]', "45.00")
            admin_page.click('button:has-text("Додати товар")')
            admin_page.wait_for_selector('text=Товар успішно додано', timeout=5000)
            print("Product creation succeeded!")

            # Filter products by search
            admin_page.fill('input[placeholder*="Пошук"]', "Тестовий Чай")
            time.sleep(0.5)

            # Locate the filtered product row
            prod_row = admin_page.locator('[data-product-id]').first
            assert prod_row.locator('input[maxlength="100"]').input_value() == "Тестовий Чай"
            print("Filtered product row verified!")

            # Test Price edit
            change_price_btn = prod_row.locator('button:has-text("Змінити")')
            change_price_btn.click()
            time.sleep(0.5)

            price_input = prod_row.locator('input[inputmode="decimal"]')
            assert price_input.input_value() == "45.00"
            price_input.fill("55.00")
            time.sleep(0.5)

            save_price_btn = prod_row.locator('button:has-text("Зберегти ціну")')
            assert save_price_btn.is_enabled()
            save_price_btn.click()
            admin_page.wait_for_selector('text=Ціну оновлено', timeout=5000)
            print("Price update verified!")

            # Audit log section of the hub
            admin_page.locator('nav[aria-label="Розділи адміністрування"] a:visible:has-text("Журнал дій")').first.click()
            admin_page.wait_for_url("**/admin/manage/audit", timeout=5000)
            admin_page.wait_for_selector('text=Тестовий Чай', timeout=5000)
            print("Navigated to Logs. Total logs rows:", admin_page.locator("#audit-entries li").count())
            assert admin_page.locator("text=Тестовий Чай").count() > 0, "Audit log should mention the created product"
            print("Audit log entry verified!")

            # The same administrator changes screen size with a page open and uses the phone menu.
            admin_page.set_viewport_size({"width": 320, "height": 700})
            admin_page.emulate_media(reduced_motion="reduce")
            picker = admin_page.get_by_role("button", name="Розділи адміністрування: Журнал дій")
            picker.click()
            admin_page.get_by_role("menuitem", name="Користувачі").click()
            admin_page.wait_for_url("**/admin/manage/users")
            admin_page.get_by_role("button", name="Додати користувача").wait_for()
            admin_page.get_by_role("button", name="Вигляд: тема й розмір").click()
            admin_page.get_by_role("menuitemradio", name="Темна тема").click()
            admin_page.locator('html[data-theme="dark"]').wait_for()
            portal = admin_page.get_by_role("navigation", name="Внутрішній портал")
            assert portal.get_by_role("link", name="Адмін").get_attribute("aria-current") == "page"
            assert portal.locator("a span").evaluate_all(
                "(labels) => labels.length > 0 && labels.every(el => el.scrollWidth <= el.clientWidth)"
            ), "the phone navigation clips a destination"
            assert admin_page.evaluate("document.documentElement.scrollWidth <= innerWidth"), "unexpected horizontal scrolling"
            admin_page.set_viewport_size({"width": 1280, "height": 800})
            admin_page.get_by_role("navigation", name="Розділи адміністрування").wait_for()
            assert admin_page.get_by_role("link", name="Користувачі", exact=True).get_attribute("aria-current") == "page"
            print("Phone section picker, dark theme and desktop navigation verified!")

            admin_context.close()
            browser.close()

    finally:
        server_process.terminate()
        server_process.wait()
        if os.path.exists(test_dir):
            shutil.rmtree(test_dir, ignore_errors=True)

    print("\n--- Summary of Console Errors ---")
    if console_errors:
        print(f"Total console issues: {len(console_errors)}")
        for err in console_errors:
            print("  ", err)
        assert len(console_errors) == 0, "Found unexpected console errors"
    else:
        print("ZERO console errors!")

if __name__ == "__main__":
    run_tests()
